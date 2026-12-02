package service

import (
	"context"
	"math"
	"time"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// Reorder maths for the low-stock report.
const (
	// SalesWindowDays is the history used to estimate daily demand.
	SalesWindowDays = 30
	// ReorderCoverDays is how many days of demand a suggested order should cover,
	// on top of the reorder level kept as safety stock.
	ReorderCoverDays = 30
)

// ReportService computes dashboard reports.
type ReportService struct {
	repo ReportRepository
	now  func() time.Time
}

// NewReportService creates a ReportService.
func NewReportService(repo ReportRepository) *ReportService {
	return &ReportService{repo: repo, now: time.Now}
}

// WithClock overrides the clock (tests only).
func (s *ReportService) WithClock(now func() time.Time) *ReportService {
	c := *s
	c.now = now
	return &c
}

// Summary returns the dashboard's headline figures.
func (s *ReportService) Summary(ctx context.Context) (domain.Summary, error) {
	return s.repo.Summary(ctx)
}

// LowStock returns colours at or below their reorder level with reorder
// advice:
//
//	avg daily sales  = net units sold in the last 30 days / 30
//	days of cover    = units left / avg daily sales (nil if nothing sold)
//	suggested order  = ceil(avg daily sales × 30) + reorder level − units left,
//	                   at least 1
func (s *ReportService) LowStock(ctx context.Context) ([]domain.LowStockItem, error) {
	items, err := s.repo.LowStock(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		adviseReorder(&items[i])
	}
	return items, nil
}

func adviseReorder(it *domain.LowStockItem) {
	sold := max(it.UnitsSold30d, 0)
	avg := float64(sold) / SalesWindowDays
	it.AvgDailySales = math.Round(avg*100) / 100
	if avg > 0 {
		cover := int(math.Floor(float64(it.UnitsLeft) / avg))
		it.DaysOfCover = &cover
	}
	target := int(math.Ceil(avg*ReorderCoverDays)) + it.ReorderLevel
	it.SuggestedOrderQty = max(target-it.UnitsLeft, 1)
}

// TopSellers ranks products or colours by net units sold over the period.
func (s *ReportService) TopSellers(ctx context.Context, period domain.Period, groupBy domain.GroupBy, limit int) ([]domain.TopSeller, error) {
	since := s.now().AddDate(0, 0, -period.Days)
	if groupBy == domain.GroupByColour {
		return s.repo.TopColours(ctx, since, limit)
	}
	return s.repo.TopProducts(ctx, since, limit)
}

// DailySales returns one row per UTC day for the period, ending today
// (e.g. 30d = today and the 29 days before it).
func (s *ReportService) DailySales(ctx context.Context, period domain.Period) ([]domain.DailySales, error) {
	today := s.now().UTC().Truncate(24 * time.Hour)
	return s.repo.DailySales(ctx, today.AddDate(0, 0, -(period.Days-1)))
}
