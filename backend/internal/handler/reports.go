package handler

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
)

// ReportHandler serves /reports. Every report is read-only and open to any
// logged-in user; stock value at cost is shown to admins only.
type ReportHandler struct {
	svc ReportService
}

// NewReportHandler creates a ReportHandler.
func NewReportHandler(svc ReportService) *ReportHandler {
	return &ReportHandler{svc: svc}
}

// SummaryResponse is the dashboard's headline figures.
type SummaryResponse struct {
	SKUCount        int    `json:"sku_count"`
	UnitsInStock    int    `json:"units_in_stock"`
	StockValue      *Money `json:"stock_value,omitempty" binding:"optional"`
	RetailValue     Money  `json:"retail_value"`
	LowStockCount   int    `json:"low_stock_count"`
	OutOfStockCount int    `json:"out_of_stock_count"`
	UnitsSold7d     int    `json:"units_sold_7d"`
	UnitsSold30d    int    `json:"units_sold_30d"`
	Revenue7d       Money  `json:"revenue_7d"`
	Revenue30d      Money  `json:"revenue_30d"`
}

// LowStockResponse is a colour that needs reordering.
type LowStockResponse struct {
	VariantID         uuid.UUID `json:"variant_id"`
	ProductID         uuid.UUID `json:"product_id"`
	ProductName       string    `json:"product_name"`
	ColourName        string    `json:"colour_name"`
	ColourHex         string    `json:"colour_hex"`
	SKU               string    `json:"sku"`
	Barcode           string    `json:"barcode"`
	UnitsLeft         int       `json:"units_left"`
	ReorderLevel      int       `json:"reorder_level"`
	UnitsSold30d      int       `json:"units_sold_30d"`
	AvgDailySales     float64   `json:"avg_daily_sales"`
	DaysOfCover       *int      `json:"days_of_cover" extensions:"x-nullable"`
	SuggestedOrderQty int       `json:"suggested_order_qty"`
}

// TopSellerResponse is a ranked product or colour.
type TopSellerResponse struct {
	Rank        int        `json:"rank"`
	ProductID   uuid.UUID  `json:"product_id"`
	ProductName string     `json:"product_name"`
	VariantID   *uuid.UUID `json:"variant_id,omitempty" binding:"optional"`
	SKU         string     `json:"sku,omitempty" binding:"optional"`
	ColourName  string     `json:"colour_name,omitempty" binding:"optional"`
	ColourHex   string     `json:"colour_hex,omitempty" binding:"optional"`
	UnitsSold   int        `json:"units_sold"`
	Revenue     Money      `json:"revenue"`
}

// DailySalesResponse is one day of the sales chart.
type DailySalesResponse struct {
	Day       string `json:"day"` // YYYY-MM-DD (UTC)
	UnitsSold int    `json:"units_sold"`
	Revenue   Money  `json:"revenue"`
}

// Summary handles GET /api/v1/reports/summary.
//
//	@Summary		Dashboard summary
//	@Description	`stock_value` (at cost) is admin-only.
//	@Tags			Reports
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	httpx.DataResponse[handler.SummaryResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Router			/reports/summary [get]
func (h *ReportHandler) Summary(w http.ResponseWriter, r *http.Request) {
	s, err := h.svc.Summary(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := SummaryResponse{
		SKUCount: s.SKUCount, UnitsInStock: s.UnitsInStock, RetailValue: money(s.RetailValue),
		LowStockCount: s.LowStockCount, OutOfStockCount: s.OutOfStockCount,
		UnitsSold7d: s.UnitsSold7d, UnitsSold30d: s.UnitsSold30d,
		Revenue7d: money(s.Revenue7d), Revenue30d: money(s.Revenue30d),
	}
	if isAdmin(r) {
		out.StockValue = moneyPtr(&s.StockValue)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[SummaryResponse]{Data: out})
}

// LowStock handles GET /api/v1/reports/low-stock.
//
//	@Summary		Low-stock colours with reorder advice
//	@Description	suggested_order_qty = 30 days of demand + reorder level − units left (minimum 1). days_of_cover is null when nothing sold in the last 30 days.
//	@Tags			Reports
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	httpx.ListResponse[handler.LowStockResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Router			/reports/low-stock [get]
func (h *ReportHandler) LowStock(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.LowStock(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]LowStockResponse, len(items))
	for i, it := range items {
		out[i] = LowStockResponse{
			VariantID: it.VariantID, ProductID: it.ProductID, ProductName: it.ProductName,
			ColourName: it.ColourName, ColourHex: it.ColourHex, SKU: it.SKU, Barcode: it.Barcode,
			UnitsLeft: it.UnitsLeft, ReorderLevel: it.ReorderLevel, UnitsSold30d: it.UnitsSold30d,
			AvgDailySales: it.AvgDailySales, DaysOfCover: it.DaysOfCover, SuggestedOrderQty: it.SuggestedOrderQty,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[LowStockResponse]{
		Data: out, Meta: httpx.Meta{Page: 1, Limit: len(out), Total: len(out)},
	})
}

// TopSellers handles GET /api/v1/reports/top-sellers.
//
// Query: period (7d|30d|90d|365d, default 30d), group_by (product|colour,
// default product), limit (1–50, default 10).
//
//	@Summary	Top sellers
//	@Tags		Reports
//	@Produce	json
//	@Security	BearerAuth
//	@Param		period		query		string	false	"Reporting window"	Enums(7d, 30d, 90d, 365d)	default(30d)
//	@Param		group_by	query		string	false	"Grouping"			Enums(product, colour)		default(product)
//	@Param		limit		query		int		false	"How many"			minimum(1)					maximum(50)	default(10)
//	@Success	200			{object}	httpx.ListResponse[handler.TopSellerResponse]
//	@Failure	401			{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure	422			{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router		/reports/top-sellers [get]
func (h *ReportHandler) TopSellers(w http.ResponseWriter, r *http.Request) {
	q := newQueryParser(r)
	period := parsePeriod(q)
	groupBy := domain.GroupByProduct
	if g := q.oneOf("group_by", []string{"product", "colour"}); g != nil {
		groupBy = domain.GroupBy(*g)
	}
	limit := 10
	if s := q.str("limit", 4); s != nil {
		n, err := strconv.Atoi(*s)
		if err != nil || n < 1 || n > 50 {
			q.fields["limit"] = "must be between 1 and 50"
		}
		limit = n
	}
	if err := q.err(); err != nil {
		writeError(w, r, err)
		return
	}
	rows, err := h.svc.TopSellers(r.Context(), period, groupBy, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]TopSellerResponse, len(rows))
	for i, t := range rows {
		out[i] = TopSellerResponse{
			Rank: i + 1, ProductID: t.ProductID, ProductName: t.ProductName,
			VariantID: t.VariantID, SKU: t.SKU, ColourName: t.ColourName, ColourHex: t.ColourHex,
			UnitsSold: t.UnitsSold, Revenue: money(t.Revenue),
		}
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[TopSellerResponse]{
		Data: out, Meta: httpx.Meta{Page: 1, Limit: limit, Total: len(out)},
	})
}

// SalesByDay handles GET /api/v1/reports/sales-by-day: one zero-filled row
// per UTC day, oldest first. Query: period (7d|30d|90d|365d, default 30d).
//
//	@Summary		Daily sales series
//	@Description	One zero-filled row per UTC day, ending today.
//	@Tags			Reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			period	query		string	false	"Reporting window"	Enums(7d, 30d, 90d, 365d)	default(30d)
//	@Success		200		{object}	httpx.ListResponse[handler.DailySalesResponse]
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/reports/sales-by-day [get]
func (h *ReportHandler) SalesByDay(w http.ResponseWriter, r *http.Request) {
	q := newQueryParser(r)
	period := parsePeriod(q)
	if err := q.err(); err != nil {
		writeError(w, r, err)
		return
	}
	days, err := h.svc.DailySales(r.Context(), period)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]DailySalesResponse, len(days))
	for i, d := range days {
		out[i] = DailySalesResponse{Day: d.Day.Format("2006-01-02"), UnitsSold: d.UnitsSold, Revenue: money(d.Revenue)}
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[DailySalesResponse]{
		Data: out, Meta: httpx.Meta{Page: 1, Limit: len(out), Total: len(out)},
	})
}

func parsePeriod(q *queryParser) domain.Period {
	s := q.str("period", 8)
	if s == nil {
		return domain.Period{Days: 30}
	}
	p, err := domain.ParsePeriod(*s)
	if err != nil {
		q.fields["period"] = err.Error()
	}
	return p
}
