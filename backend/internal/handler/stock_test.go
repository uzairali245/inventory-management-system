package handler_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

var _ = Describe("Stock movement endpoints", func() {
	var (
		ctrl       *gomock.Controller
		stock      *mocks.MockStockService
		srv        http.Handler
		staffToken string
		staffID    uuid.UUID
		movement   domain.Movement
		variant    domain.Variant
	)

	ts := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		stock = mocks.NewMockStockService(ctrl)
		tm, _ := auth.NewTokenManager("handler-spec-secret-0123456789abcdef", 15*time.Minute)
		staffID = uuid.New()
		staffToken, _, _ = tm.Issue(staffID, domain.RoleStaff)
		srv = router.New(router.Deps{
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Tokens: tm, Health: handler.NewHealthHandler(fakePinger{}),
			Stock: handler.NewStockHandler(stock),
		})
		variant = domain.Variant{
			ID: uuid.MustParse("44444444-4444-4444-4444-444444444444"), ProductID: uuid.MustParse("33333333-3333-3333-3333-333333333333"),
			ProductName: "Premium Chiffon Square", ColourName: "Dusty Rose", SKU: "CHF-SQ-DROSE", Barcode: "5012345000015",
			QuantityOnHand: 2, ReorderLevel: 5,
		}
		price := decimal.RequireFromString("12.9")
		movement = domain.Movement{
			ID: uuid.MustParse("55555555-5555-5555-5555-555555555555"), VariantID: variant.ID, UserID: &staffID,
			Type: domain.MovementSale, Quantity: -1, UnitPrice: &price, CreatedAt: ts,
			SKU: variant.SKU, ColourName: variant.ColourName, Barcode: variant.Barcode,
			ProductID: variant.ProductID, ProductName: variant.ProductName,
		}
	})

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/movements", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+staffToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+staffToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	Describe("POST /api/v1/movements", func() {
		It("scan-sells by barcode: 201 with the movement and the colour's new stock", func() {
			bc := "5012345000015"
			stock.EXPECT().RecordMovement(gomock.Any(), domain.Principal{UserID: staffID, Role: domain.RoleStaff},
				service.RecordMovementInput{Ref: domain.VariantRef{Barcode: &bc}, Type: domain.MovementSale, Quantity: 1}).
				Return(service.MovementResult{Movement: movement, Variant: variant}, nil)

			rec := post(`{"barcode":"5012345000015","type":"sale","quantity":1}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusCreated))
			Expect(rec.Header().Get("Location")).To(Equal("/api/v1/movements/55555555-5555-5555-5555-555555555555"))
			Expect(rec.Body.String()).To(MatchJSON(`{"data":{
				"id":"55555555-5555-5555-5555-555555555555","type":"sale","quantity":-1,"unit_price":"12.90","note":"",
				"variant_id":"44444444-4444-4444-4444-444444444444","sku":"CHF-SQ-DROSE","colour_name":"Dusty Rose",
				"barcode":"5012345000015","product_id":"33333333-3333-3333-3333-333333333333",
				"product_name":"Premium Chiffon Square","user_id":"` + staffID.String() + `","user_name":null,
				"created_at":"2026-12-01T10:30:00Z",
				"variant":{"id":"44444444-4444-4444-4444-444444444444","sku":"CHF-SQ-DROSE","colour_name":"Dusty Rose",
				           "product_name":"Premium Chiffon Square","units_left":2,"reorder_level":5,"is_low_stock":true}}}`))
		})

		It("returns 409 insufficient_stock with available and requested", func() {
			stock.EXPECT().RecordMovement(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(service.MovementResult{}, &domain.InsufficientStockError{Available: 2, Requested: 3})
			rec := post(`{"variant_id":"44444444-4444-4444-4444-444444444444","type":"sale","quantity":3}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusConflict))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"insufficient_stock",
				"message":"only 2 in stock, 3 requested","details":{"available":2,"requested":3}}}`))
		})

		It("passes conflict details through (return_exceeds_sales)", func() {
			stock.EXPECT().RecordMovement(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(service.MovementResult{}, &domain.ConflictError{Code: "return_exceeds_sales", Message: "nope",
					Details: map[string]int{"units_sold": 1, "requested": 2}})
			rec := post(`{"variant_id":"44444444-4444-4444-4444-444444444444","type":"return","quantity":2}`)
			Expect(rec.Body.String()).To(ContainSubstring(`"details":{"requested":2,"units_sold":1}`))
		})

		It("returns 403 when staff record an admin-only type", func() {
			stock.EXPECT().RecordMovement(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(service.MovementResult{}, &domain.ForbiddenError{Message: "only admins can record damaged movements"})
			rec := post(`{"variant_id":"44444444-4444-4444-4444-444444444444","type":"damaged","quantity":1}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusForbidden))
			Expect(rec.Body.String()).To(ContainSubstring("only admins can record damaged movements"))
		})

		DescribeTable("validates the request",
			func(body string, details string) {
				rec := post(body)
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
				Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"validation_failed",
					"message":"one or more fields are invalid","details":` + details + `}}`))
			},
			Entry("no colour", `{"type":"sale","quantity":1}`,
				`{"variant_id":"provide either variant_id or barcode"}`),
			Entry("both id and barcode", `{"variant_id":"44444444-4444-4444-4444-444444444444","barcode":"5012345000015","type":"sale","quantity":1}`,
				`{"variant_id":"provide either variant_id or barcode"}`),
			Entry("unknown type, missing quantity", `{"barcode":"5012345000015","type":"stolen"}`,
				`{"type":"must be one of: restock, sale, return, adjustment, damaged","quantity":"is required"}`),
			Entry("zero sale", `{"barcode":"5012345000015","type":"sale","quantity":0}`,
				`{"quantity":"must be between 1 and 100000"}`),
			Entry("negative sale", `{"barcode":"5012345000015","type":"sale","quantity":-2}`,
				`{"quantity":"must be between 1 and 100000"}`),
			Entry("zero adjustment", `{"barcode":"5012345000015","type":"adjustment","quantity":0}`,
				`{"quantity":"must be a non-zero number between -100000 and 100000"}`),
			Entry("bad price and barcode", `{"barcode":"50-12","type":"sale","quantity":1,"unit_price":"1.234"}`,
				`{"barcode":"must contain only letters and digits","unit_price":"must have at most 2 decimal places"}`),
		)

		It("accepts a negative adjustment", func() {
			stock.EXPECT().RecordMovement(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ any, _ domain.Principal, in service.RecordMovementInput) (service.MovementResult, error) {
					Expect(in.Quantity).To(Equal(-3))
					return service.MovementResult{Movement: movement, Variant: variant}, nil
				})
			Expect(post(`{"barcode":"5012345000015","type":"adjustment","quantity":-3}`).Result()).To(HaveHTTPStatus(http.StatusCreated))
		})
	})

	Describe("GET /api/v1/movements", func() {
		It("parses filters; a plain 'to' date includes that whole day", func() {
			from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
			to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) // end of 1 Dec
			sale := domain.MovementSale
			stock.EXPECT().ListMovements(gomock.Any(), domain.MovementFilter{
				VariantID: &variant.ID, Type: &sale, From: &from, To: &to,
			}, domain.Page{Page: 1, Limit: 50}).Return([]domain.Movement{movement}, 1, nil)

			rec := get("/api/v1/movements?variant_id=" + variant.ID.String() + "&type=sale&from=2026-11-01&to=2026-12-01&limit=50")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(rec.Body.String()).To(ContainSubstring(`"meta":{"page":1,"limit":50,"total":1}`))
		})

		It("accepts RFC 3339 timestamps", func() {
			from := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
			stock.EXPECT().ListMovements(gomock.Any(), domain.MovementFilter{From: &from}, gomock.Any()).Return(nil, 0, nil)
			Expect(get("/api/v1/movements?from=2026-12-01T09:00:00Z").Result()).To(HaveHTTPStatus(http.StatusOK))
		})

		It("rejects bad filters", func() {
			rec := get("/api/v1/movements?type=lost&from=yesterday&product_id=1")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(ContainSubstring(`"type":"must be one of: restock, sale, return, adjustment, damaged"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"from":"must be a date (2026-12-01) or RFC 3339 timestamp"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"product_id":"must be a UUID"`))

			rec = get("/api/v1/movements?from=2026-12-05&to=2026-12-01")
			Expect(rec.Body.String()).To(ContainSubstring(`"to":"must be after from"`))
		})
	})

	Describe("GET /api/v1/variants/{id}/movements", func() {
		It("returns 404 for an unknown colour", func() {
			stock.EXPECT().VariantMovements(gomock.Any(), variant.ID, gomock.Any()).Return(nil, 0, domain.ErrNotFound)
			Expect(get("/api/v1/variants/" + variant.ID.String() + "/movements").Result()).To(HaveHTTPStatus(http.StatusNotFound))
		})
	})

	Describe("the ledger is append-only", func() {
		DescribeTable("has no update or delete routes",
			func(method string) {
				req := httptest.NewRequest(method, "/api/v1/movements/"+movement.ID.String(), strings.NewReader(`{}`))
				req.Header.Set("Authorization", "Bearer "+staffToken)
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, req)
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusMethodNotAllowed))
				Expect(rec.Header().Get("Allow")).To(ContainSubstring("GET"))
			},
			Entry("PATCH", "PATCH"), Entry("PUT", "PUT"), Entry("DELETE", "DELETE"),
		)
	})
})
