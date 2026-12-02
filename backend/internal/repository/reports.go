package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// ReportRepo runs read-only report queries.
type ReportRepo struct {
	q *dbgen.Queries
}

// NewReportRepo creates a ReportRepo.
func NewReportRepo(pool *pgxpool.Pool) *ReportRepo {
	return &ReportRepo{q: dbgen.New(pool)}
}

// Summary returns the dashboard's headline figures.
func (r *ReportRepo) Summary(ctx context.Context) (domain.Summary, error) {
	s, err := r.q.ReportSummary(ctx)
	if err != nil {
		return domain.Summary{}, err
	}
	return domain.Summary{
		SKUCount: int(s.SkuCount), UnitsInStock: int(s.UnitsInStock),
		StockValue: s.StockValue, RetailValue: s.RetailValue,
		LowStockCount: int(s.LowStockCount), OutOfStockCount: int(s.OutOfStockCount),
		UnitsSold7d: int(s.UnitsSold7d), UnitsSold30d: int(s.UnitsSold30d),
		Revenue7d: s.Revenue7d, Revenue30d: s.Revenue30d,
	}, nil
}

// LowStock returns colours at or below their reorder level, most urgent first.
func (r *ReportRepo) LowStock(ctx context.Context) ([]domain.LowStockItem, error) {
	rows, err := r.q.ReportLowStock(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.LowStockItem, len(rows))
	for i, row := range rows {
		out[i] = domain.LowStockItem{
			VariantID: row.VariantID, ProductID: row.ProductID, ProductName: row.ProductName,
			ColourName: row.ColourName, ColourHex: row.ColourHex, SKU: row.Sku, Barcode: row.Barcode,
			UnitsLeft: int(row.UnitsLeft), ReorderLevel: int(row.ReorderLevel), UnitsSold30d: int(row.UnitsSold30d),
		}
	}
	return out, nil
}

// TopColours ranks colours by net units sold since a time.
func (r *ReportRepo) TopColours(ctx context.Context, since time.Time, limit int) ([]domain.TopSeller, error) {
	rows, err := r.q.ReportTopSellingColours(ctx, dbgen.ReportTopSellingColoursParams{Since: since, Lim: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]domain.TopSeller, len(rows))
	for i, row := range rows {
		id := row.VariantID
		out[i] = domain.TopSeller{
			ProductID: row.ProductID, ProductName: row.ProductName,
			VariantID: &id, SKU: row.Sku, ColourName: row.ColourName, ColourHex: row.ColourHex,
			UnitsSold: int(row.UnitsSold), Revenue: row.Revenue,
		}
	}
	return out, nil
}

// TopProducts ranks designs by net units sold since a time.
func (r *ReportRepo) TopProducts(ctx context.Context, since time.Time, limit int) ([]domain.TopSeller, error) {
	rows, err := r.q.ReportTopSellingProducts(ctx, dbgen.ReportTopSellingProductsParams{Since: since, Lim: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]domain.TopSeller, len(rows))
	for i, row := range rows {
		out[i] = domain.TopSeller{
			ProductID: row.ProductID, ProductName: row.ProductName,
			UnitsSold: int(row.UnitsSold), Revenue: row.Revenue,
		}
	}
	return out, nil
}

// DailySales returns one zero-filled row per UTC day from since's day to today.
func (r *ReportRepo) DailySales(ctx context.Context, since time.Time) ([]domain.DailySales, error) {
	rows, err := r.q.ReportDailySales(ctx, since)
	if err != nil {
		return nil, err
	}
	out := make([]domain.DailySales, len(rows))
	for i, row := range rows {
		out[i] = domain.DailySales{Day: row.Day, UnitsSold: int(row.UnitsSold), Revenue: row.Revenue}
	}
	return out, nil
}
