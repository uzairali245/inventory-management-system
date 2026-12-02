package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// StockRepo stores the stock ledger.
type StockRepo struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

// NewStockRepo creates a StockRepo.
func NewStockRepo(pool *pgxpool.Pool) *StockRepo {
	return &StockRepo{pool: pool, q: dbgen.New(pool)}
}

// InVariantTx locks one colour row (SELECT ... FOR UPDATE), then runs fn in
// the same transaction. Concurrent movements on the same colour queue behind
// the lock, so each one sees the stock level left by the previous one; that
// is what prevents overselling. fn returning an error rolls everything back.
//
// An unknown colour returns domain.ErrNotFound.
func (r *StockRepo) InVariantTx(ctx context.Context, ref domain.VariantRef,
	fn func(ctx context.Context, tx StockTx, v domain.Variant) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		var (
			row dbgen.LockVariantRow
			err error
		)
		switch {
		case ref.ID != nil:
			row, err = q.LockVariant(ctx, *ref.ID)
		case ref.Barcode != nil:
			var b dbgen.LockVariantByBarcodeRow
			b, err = q.LockVariantByBarcode(ctx, *ref.Barcode)
			row = dbgen.LockVariantRow(b)
		default:
			return errors.New("variant reference needs an id or a barcode")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock variant: %w", err)
		}
		v := toVariant(dbgen.ProductVariant{
			ID: row.ID, ProductID: row.ProductID, ColourName: row.ColourName, ColourHex: row.ColourHex,
			Sku: row.Sku, Barcode: row.Barcode, PriceOverride: row.PriceOverride,
			QuantityOnHand: row.QuantityOnHand, ReorderLevel: row.ReorderLevel,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		v.ProductName, v.ProductIsActive, v.UnitPrice = row.ProductName, row.ProductIsActive, row.UnitPrice
		return fn(ctx, &stockTx{q: q}, v)
	})
}

type stockTx struct {
	q *dbgen.Queries
}

func (t *stockTx) NetUnitsSold(ctx context.Context, variantID uuid.UUID) (int, error) {
	n, err := t.q.NetUnitsSold(ctx, variantID)
	return int(n), err
}

func (t *stockTx) InsertMovement(ctx context.Context, m domain.Movement) (domain.Movement, error) {
	row, err := t.q.CreateMovement(ctx, dbgen.CreateMovementParams{
		VariantID: m.VariantID, UserID: m.UserID, Type: string(m.Type),
		Quantity: int32(m.Quantity), UnitPrice: nullDec(m.UnitPrice), Note: m.Note,
	})
	if err != nil {
		return domain.Movement{}, fmt.Errorf("insert movement: %w", err)
	}
	out := m
	out.ID, out.CreatedAt = row.ID, row.CreatedAt
	return out, nil
}

func (t *stockTx) ApplyDelta(ctx context.Context, variantID uuid.UUID, delta int) (int, error) {
	row, err := t.q.AdjustVariantQuantity(ctx, dbgen.AdjustVariantQuantityParams{ID: variantID, Delta: int32(delta)})
	if err != nil {
		// The CHECK (quantity_on_hand >= 0) is a last line of defence; the
		// service checks first, under the lock, so this should not happen.
		return 0, fmt.Errorf("apply stock delta: %w", err)
	}
	return int(row.QuantityOnHand), nil
}

func toMovement(row dbgen.GetMovementDetailRow) domain.Movement {
	return domain.Movement{
		ID: row.ID, VariantID: row.VariantID, UserID: row.UserID, Type: domain.MovementType(row.Type),
		Quantity: int(row.Quantity), UnitPrice: decPtr(row.UnitPrice), Note: row.Note, CreatedAt: row.CreatedAt,
		SKU: row.Sku, ColourName: row.ColourName, Barcode: row.Barcode,
		ProductID: row.ProductID, ProductName: row.ProductName, UserName: row.UserName,
	}
}

// GetMovement returns one ledger row with its colour, product and user.
func (r *StockRepo) GetMovement(ctx context.Context, id uuid.UUID) (domain.Movement, error) {
	row, err := r.q.GetMovementDetail(ctx, id)
	if err != nil {
		return domain.Movement{}, notFound(err)
	}
	return toMovement(row), nil
}

// ListMovements returns a filtered page of the ledger, newest first.
func (r *StockRepo) ListMovements(ctx context.Context, f domain.MovementFilter, p domain.Page) ([]domain.Movement, int, error) {
	var typ *string
	if f.Type != nil {
		s := string(*f.Type)
		typ = &s
	}
	rows, err := r.q.ListMovements(ctx, dbgen.ListMovementsParams{
		VariantID: f.VariantID, ProductID: f.ProductID, Type: typ, FromTime: f.From, ToTime: f.To,
		Lim: int32(p.Limit), Off: int32(p.Offset()),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list movements: %w", err)
	}
	total, err := r.q.CountMovements(ctx, dbgen.CountMovementsParams{
		VariantID: f.VariantID, ProductID: f.ProductID, Type: typ, FromTime: f.From, ToTime: f.To,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count movements: %w", err)
	}
	out := make([]domain.Movement, len(rows))
	for i, row := range rows {
		out[i] = toMovement(dbgen.GetMovementDetailRow(row))
	}
	return out, int(total), nil
}

// VariantExists reports whether a colour exists.
func (r *StockRepo) VariantExists(ctx context.Context, id uuid.UUID) (bool, error) {
	_, err := r.q.GetVariant(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
