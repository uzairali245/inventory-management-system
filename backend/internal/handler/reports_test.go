package handler_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler/mocks"
	"github.com/uzairali245/inventory-management-system/backend/internal/router"
)

var _ = Describe("Report endpoints", func() {
	var (
		ctrl       *gomock.Controller
		reports    *mocks.MockReportService
		srv        http.Handler
		adminToken string
		staffToken string
	)
	dec := decimal.RequireFromString

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		reports = mocks.NewMockReportService(ctrl)
		tm, _ := auth.NewTokenManager("handler-spec-secret-0123456789abcdef", 15*time.Minute)
		adminToken, _, _ = tm.Issue(uuid.New(), domain.RoleAdmin)
		staffToken, _, _ = tm.Issue(uuid.New(), domain.RoleStaff)
		srv = router.New(router.Deps{
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Tokens: tm, Health: handler.NewHealthHandler(fakePinger{}),
			Reports: handler.NewReportHandler(reports),
		})
	})

	get := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	summary := domain.Summary{
		SKUCount: 34, UnitsInStock: 424, StockValue: dec("1546.6"), RetailValue: dec("5000"),
		LowStockCount: 8, OutOfStockCount: 1, UnitsSold7d: 120, UnitsSold30d: 500,
		Revenue7d: dec("1500.5"), Revenue30d: dec("6200"),
	}

	It("requires login", func() {
		Expect(get("/api/v1/reports/summary", "").Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
	})

	Describe("GET /api/v1/reports/summary", func() {
		It("shows stock value at cost to admins", func() {
			reports.EXPECT().Summary(gomock.Any()).Return(summary, nil)
			Expect(get("/api/v1/reports/summary", adminToken).Body.String()).To(MatchJSON(`{"data":{
				"sku_count":34,"units_in_stock":424,"stock_value":"1546.60","retail_value":"5000.00",
				"low_stock_count":8,"out_of_stock_count":1,"units_sold_7d":120,"units_sold_30d":500,
				"revenue_7d":"1500.50","revenue_30d":"6200.00"}}`))
		})

		It("hides it from staff", func() {
			reports.EXPECT().Summary(gomock.Any()).Return(summary, nil)
			Expect(get("/api/v1/reports/summary", staffToken).Body.String()).NotTo(ContainSubstring("stock_value"))
		})
	})

	Describe("GET /api/v1/reports/low-stock", func() {
		It("includes reorder advice", func() {
			cover := 2
			reports.EXPECT().LowStock(gomock.Any()).Return([]domain.LowStockItem{{
				VariantID:   uuid.MustParse("44444444-4444-4444-4444-444444444444"),
				ProductID:   uuid.MustParse("33333333-3333-3333-3333-333333333333"),
				ProductName: "Premium Chiffon Square", ColourName: "Dusty Rose", ColourHex: "#D8A7A7",
				SKU: "CHF-SQ-DROSE", Barcode: "5012345000015", UnitsLeft: 4, ReorderLevel: 5, UnitsSold30d: 60,
				AvgDailySales: 2, DaysOfCover: &cover, SuggestedOrderQty: 61,
			}}, nil)
			Expect(get("/api/v1/reports/low-stock", staffToken).Body.String()).To(MatchJSON(`{"data":[{
				"variant_id":"44444444-4444-4444-4444-444444444444","product_id":"33333333-3333-3333-3333-333333333333",
				"product_name":"Premium Chiffon Square","colour_name":"Dusty Rose","colour_hex":"#D8A7A7",
				"sku":"CHF-SQ-DROSE","barcode":"5012345000015","units_left":4,"reorder_level":5,"units_sold_30d":60,
				"avg_daily_sales":2,"days_of_cover":2,"suggested_order_qty":61}],
				"meta":{"page":1,"limit":1,"total":1}}`))
		})
	})

	Describe("GET /api/v1/reports/top-sellers", func() {
		It("defaults to 30 days, by product, top 10, with ranks", func() {
			reports.EXPECT().TopSellers(gomock.Any(), domain.Period{Days: 30}, domain.GroupByProduct, 10).
				Return([]domain.TopSeller{
					{ProductID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), ProductName: "A", UnitsSold: 9, Revenue: dec("90")},
					{ProductID: uuid.MustParse("66666666-6666-6666-6666-666666666666"), ProductName: "B", UnitsSold: 4, Revenue: dec("40")},
				}, nil)
			Expect(get("/api/v1/reports/top-sellers", staffToken).Body.String()).To(MatchJSON(`{"data":[
				{"rank":1,"product_id":"33333333-3333-3333-3333-333333333333","product_name":"A","units_sold":9,"revenue":"90.00"},
				{"rank":2,"product_id":"66666666-6666-6666-6666-666666666666","product_name":"B","units_sold":4,"revenue":"40.00"}],
				"meta":{"page":1,"limit":10,"total":2}}`))
		})

		It("groups by colour over a chosen period", func() {
			vid := uuid.MustParse("44444444-4444-4444-4444-444444444444")
			reports.EXPECT().TopSellers(gomock.Any(), domain.Period{Days: 7}, domain.GroupByColour, 3).
				Return([]domain.TopSeller{{ProductName: "A", VariantID: &vid, SKU: "CHF-SQ-DROSE",
					ColourName: "Dusty Rose", ColourHex: "#D8A7A7", UnitsSold: 5, Revenue: dec("64.95")}}, nil)
			body := get("/api/v1/reports/top-sellers?period=7d&group_by=colour&limit=3", staffToken).Body.String()
			Expect(body).To(ContainSubstring(`"colour_name":"Dusty Rose"`))
			Expect(body).To(ContainSubstring(`"variant_id":"44444444-4444-4444-4444-444444444444"`))
		})

		It("rejects bad parameters", func() {
			rec := get("/api/v1/reports/top-sellers?period=2w&group_by=size&limit=500", staffToken)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"validation_failed","message":"one or more fields are invalid","details":{
				"period":"must be one of: 7d, 30d, 90d, 365d",
				"group_by":"must be one of: product, colour",
				"limit":"must be between 1 and 50"}}}`))
		})
	})

	Describe("GET /api/v1/reports/sales-by-day", func() {
		It("returns dated rows", func() {
			reports.EXPECT().DailySales(gomock.Any(), domain.Period{Days: 7}).Return([]domain.DailySales{
				{Day: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), UnitsSold: 0, Revenue: decimal.Zero},
				{Day: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), UnitsSold: 4, Revenue: dec("51.96")},
			}, nil)
			Expect(get("/api/v1/reports/sales-by-day?period=7d", staffToken).Body.String()).To(MatchJSON(`{"data":[
				{"day":"2026-12-02","units_sold":0,"revenue":"0.00"},
				{"day":"2026-12-03","units_sold":4,"revenue":"51.96"}],
				"meta":{"page":1,"limit":2,"total":2}}`))
		})
	})
})
