package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

// StockService records stock movements (restock, sale, return, adjustment,
// damaged) and reads the ledger.
type StockService struct {
	repo StockRepository
}

// NewStockService creates a StockService.
func NewStockService(repo StockRepository) *StockService {
	return &StockService{repo: repo}
}

// RecordMovementInput is one stock change. Quantity is a positive number of
// units for every type except adjustment, where it is a signed correction
// (e.g. -2 after a stock count finds two fewer).
type RecordMovementInput struct {
	Ref       domain.VariantRef
	Type      domain.MovementType
	Quantity  int
	UnitPrice *decimal.Decimal // sales/returns only; defaults to the colour's price
	Note      string
}

// MovementResult is the recorded movement and the colour's new stock level.
type MovementResult struct {
	Movement domain.Movement
	Variant  domain.Variant
}

// RecordMovement applies a stock change atomically. Under the colour's row
// lock it checks stock (no overselling), checks returns against sales,
// appends to the ledger and updates units on hand.
func (s *StockService) RecordMovement(ctx context.Context, actor domain.Principal, in RecordMovementInput) (MovementResult, error) {
	if in.Type.AdminOnly() && !actor.IsAdmin() {
		return MovementResult{}, &domain.ForbiddenError{Message: fmt.Sprintf("only admins can record %s movements", in.Type)}
	}
	if in.UnitPrice != nil && !in.Type.Priced() {
		return MovementResult{}, &domain.ValidationError{Fields: map[string]string{
			"unit_price": "only allowed for sales and returns"}}
	}
	delta := in.Quantity
	if dir := in.Type.Direction(); dir != 0 {
		delta = dir * in.Quantity
	}

	var result MovementResult
	err := s.repo.InVariantTx(ctx, in.Ref, func(ctx context.Context, tx repository.StockTx, v domain.Variant) error {
		if delta < 0 && v.QuantityOnHand+delta < 0 {
			return &domain.InsufficientStockError{Available: v.QuantityOnHand, Requested: -delta}
		}
		if in.Type == domain.MovementReturn {
			sold, err := tx.NetUnitsSold(ctx, v.ID)
			if err != nil {
				return fmt.Errorf("count sales: %w", err)
			}
			if in.Quantity > sold {
				return &domain.ConflictError{
					Code:    "return_exceeds_sales",
					Message: fmt.Sprintf("only %d sold (net of returns), cannot return %d", sold, in.Quantity),
					Details: map[string]int{"units_sold": sold, "requested": in.Quantity},
				}
			}
		}

		price := in.UnitPrice
		if in.Type.Priced() && price == nil {
			p := v.UnitPrice
			price = &p
		}
		userID := actor.UserID
		m, err := tx.InsertMovement(ctx, domain.Movement{
			VariantID: v.ID, UserID: &userID, Type: in.Type, Quantity: delta,
			UnitPrice: price, Note: strings.TrimSpace(in.Note),
		})
		if err != nil {
			return err
		}
		left, err := tx.ApplyDelta(ctx, v.ID, delta)
		if err != nil {
			return err
		}

		m.SKU, m.ColourName, m.Barcode = v.SKU, v.ColourName, v.Barcode
		m.ProductID, m.ProductName = v.ProductID, v.ProductName
		v.QuantityOnHand = left
		result = MovementResult{Movement: m, Variant: v}
		return nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		if in.Ref.Barcode != nil {
			return MovementResult{}, &domain.ValidationError{Fields: map[string]string{"barcode": "no colour has this barcode"}}
		}
		return MovementResult{}, &domain.ValidationError{Fields: map[string]string{"variant_id": "does not exist"}}
	}
	return result, err
}

// GetMovement returns one ledger row.
func (s *StockService) GetMovement(ctx context.Context, id uuid.UUID) (domain.Movement, error) {
	return s.repo.GetMovement(ctx, id)
}

// ListMovements returns a filtered page of the ledger, newest first.
func (s *StockService) ListMovements(ctx context.Context, f domain.MovementFilter, p domain.Page) ([]domain.Movement, int, error) {
	return s.repo.ListMovements(ctx, f, p)
}

// VariantMovements returns one colour's history (404 if the colour is unknown).
func (s *StockService) VariantMovements(ctx context.Context, variantID uuid.UUID, p domain.Page) ([]domain.Movement, int, error) {
	ok, err := s.repo.VariantExists(ctx, variantID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, domain.ErrNotFound
	}
	return s.repo.ListMovements(ctx, domain.MovementFilter{VariantID: &variantID}, p)
}
