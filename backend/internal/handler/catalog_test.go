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

var _ = Describe("Catalogue endpoints", func() {
	var (
		ctrl       *gomock.Controller
		catalog    *mocks.MockCatalogService
		srv        http.Handler
		adminToken string
		staffToken string
		product    domain.Product
		stock      domain.VariantStock
	)

	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	dec := decimal.RequireFromString

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		catalog = mocks.NewMockCatalogService(ctrl)
		tm, _ := auth.NewTokenManager("handler-spec-secret-0123456789abcdef", 15*time.Minute)
		adminToken, _, _ = tm.Issue(uuid.New(), domain.RoleAdmin)
		staffToken, _, _ = tm.Issue(uuid.New(), domain.RoleStaff)
		srv = router.New(router.Deps{
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Tokens: tm, Health: handler.NewHealthHandler(fakePinger{}),
			Catalog: handler.NewCatalogHandler(catalog),
		})
		catID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
		catName := "Everyday"
		product = domain.Product{
			ID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), Name: "Premium Chiffon Square",
			CategoryID: &catID, CategoryName: &catName, Material: "chiffon", Style: "square",
			BasePrice: dec("12.99"), CostPrice: dec("4.50"), IsActive: true, CreatedAt: ts, UpdatedAt: ts,
		}
		stock = domain.VariantStock{
			VariantID: uuid.MustParse("44444444-4444-4444-4444-444444444444"), ProductID: product.ID,
			ProductName: product.Name, ColourName: "Dusty Rose", ColourHex: "#D8A7A7", SKU: "CHF-SQ-DROSE",
			Barcode: "5012345000015", UnitPrice: dec("12.99"), UnitsLeft: 17, ReorderLevel: 5,
			UnitsReceived: 20, UnitsSold: 3, Revenue: dec("38.97"), StockValue: dec("76.50"),
			CreatedAt: ts, UpdatedAt: ts,
		}
	})

	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rdr)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	Describe("access control", func() {
		DescribeTable("staff cannot write the catalogue",
			func(method, path, body string) {
				Expect(do(method, path, staffToken, body).Result()).To(HaveHTTPStatus(http.StatusForbidden))
			},
			Entry("create category", "POST", "/api/v1/categories", `{"name":"X"}`),
			Entry("create product", "POST", "/api/v1/products", `{}`),
			Entry("update product", "PATCH", "/api/v1/products/"+uuid.NewString(), `{}`),
			Entry("archive product", "DELETE", "/api/v1/products/"+uuid.NewString(), ``),
			Entry("create variant", "POST", "/api/v1/products/"+uuid.NewString()+"/variants", `{}`),
			Entry("update variant", "PATCH", "/api/v1/variants/"+uuid.NewString(), `{}`),
			Entry("delete variant", "DELETE", "/api/v1/variants/"+uuid.NewString(), ``),
		)

		It("requires login to read", func() {
			Expect(do("GET", "/api/v1/products", "", "").Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
		})
	})

	Describe("GET /api/v1/products", func() {
		item := func() domain.ProductListItem {
			return domain.ProductListItem{
				Product: product, VariantCount: 1, UnitsInStock: 3, HasLowStock: true,
				Variants: []domain.Variant{{ID: stock.VariantID, ColourName: "Dusty Rose", ColourHex: "#D8A7A7",
					QuantityOnHand: 3, ReorderLevel: 5}},
			}
		}

		It("parses every filter and returns swatches with pagination meta", func() {
			catID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
			search, material, style := "chiffon", "chiffon", "square"
			catalog.EXPECT().ListProducts(gomock.Any(), domain.ProductFilter{
				Search: &search, Material: &material, Style: &style, CategoryID: &catID,
				LowStockOnly: true, Status: domain.ProductStatusAll, Sort: "-base_price",
			}, domain.Page{Page: 2, Limit: 10}).Return([]domain.ProductListItem{item()}, 11, nil)

			rec := do("GET", "/api/v1/products?search=chiffon&material=chiffon&style=square&category_id="+catID.String()+
				"&low_stock=true&status=all&sort=-base_price&page=2&limit=10", staffToken, "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			body := rec.Body.String()
			Expect(body).To(ContainSubstring(`"meta":{"page":2,"limit":10,"total":11}`))
			Expect(body).To(ContainSubstring(`"colours":[{"id":"44444444-4444-4444-4444-444444444444","colour_name":"Dusty Rose","colour_hex":"#D8A7A7","units_left":3,"is_low_stock":true}]`))
			Expect(body).To(ContainSubstring(`"category":{"id":"22222222-2222-2222-2222-222222222222","name":"Everyday"}`))
			Expect(body).To(ContainSubstring(`"base_price":"12.99"`))
		})

		It("hides cost price from staff but shows it to admins", func() {
			catalog.EXPECT().ListProducts(gomock.Any(), gomock.Any(), gomock.Any()).Return([]domain.ProductListItem{item()}, 1, nil).Times(2)
			Expect(do("GET", "/api/v1/products", staffToken, "").Body.String()).NotTo(ContainSubstring("cost_price"))
			Expect(do("GET", "/api/v1/products", adminToken, "").Body.String()).To(ContainSubstring(`"cost_price":"4.50"`))
		})

		It("uses sensible defaults", func() {
			catalog.EXPECT().ListProducts(gomock.Any(),
				domain.ProductFilter{Status: domain.ProductStatusActive, Sort: "name"},
				domain.Page{Page: 1, Limit: 20}).Return(nil, 0, nil)
			rec := do("GET", "/api/v1/products", staffToken, "")
			Expect(rec.Body.String()).To(MatchJSON(`{"data":[],"meta":{"page":1,"limit":20,"total":0}}`))
		})

		It("reports every bad query parameter at once", func() {
			rec := do("GET", "/api/v1/products?material=wool&sort=price&category_id=x&low_stock=maybe&status=gone&page=0", staffToken, "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"validation_failed","message":"one or more fields are invalid","details":{
				"material":"must be one of: chiffon, jersey, modal, silk, cotton, crepe, satin, viscose, linen",
				"sort":"must be one of: name, -name, created_at, -created_at, base_price, -base_price",
				"category_id":"must be a UUID",
				"low_stock":"must be true or false",
				"status":"must be one of: active, archived, all",
				"page":"must be a positive integer"}}}`))
		})
	})

	Describe("GET /api/v1/products/{id}", func() {
		It("embeds each colour's received / sold / left", func() {
			catalog.EXPECT().GetProduct(gomock.Any(), product.ID).
				Return(domain.ProductDetail{Product: product, Variants: []domain.VariantStock{stock}}, nil)
			rec := do("GET", "/api/v1/products/"+product.ID.String(), staffToken, "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			body := rec.Body.String()
			Expect(body).To(ContainSubstring(`"units_received":20`))
			Expect(body).To(ContainSubstring(`"units_sold":3`))
			Expect(body).To(ContainSubstring(`"units_left":17`))
			Expect(body).To(ContainSubstring(`"revenue":"38.97"`))
			Expect(body).NotTo(ContainSubstring("stock_value")) // staff
		})
	})

	Describe("POST /api/v1/products", func() {
		It("creates a product: 201 + Location, money accepted as string or number", func() {
			catalog.EXPECT().CreateProduct(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ any, _ domain.Principal, in service.CreateProductInput) (domain.Product, error) {
					Expect(in.BasePrice.String()).To(Equal("12.99"))
					Expect(in.CostPrice.String()).To(Equal("4.5"))
					Expect(*in.LengthCm).To(Equal(115))
					return product, nil
				})
			rec := do("POST", "/api/v1/products", adminToken, `{"name":"Premium Chiffon Square","material":"chiffon",
				"style":"square","base_price":"12.99","cost_price":4.50,"length_cm":115,"width_cm":115}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusCreated))
			Expect(rec.Header().Get("Location")).To(Equal("/api/v1/products/" + product.ID.String()))
		})

		It("validates every field", func() {
			rec := do("POST", "/api/v1/products", adminToken, `{"name":" ","material":"wool","style":"",
				"base_price":"-1","cost_price":"1.999","length_cm":0,"image_url":"ftp://x"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"validation_failed","message":"one or more fields are invalid","details":{
				"name":"is required",
				"material":"must be one of: chiffon, jersey, modal, silk, cotton, crepe, satin, viscose, linen",
				"style":"is required",
				"base_price":"must not be negative",
				"cost_price":"must have at most 2 decimal places",
				"length_cm":"must be between 1 and 1000",
				"image_url":"must be an http(s) URL (max 2048 characters)"}}}`))
		})

		It("reports a missing price", func() {
			rec := do("POST", "/api/v1/products", adminToken, `{"name":"X","material":"silk","style":"square"}`)
			Expect(rec.Body.String()).To(ContainSubstring(`"base_price":"is required"`))
		})

		It("maps an unknown category to 422", func() {
			catalog.EXPECT().CreateProduct(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(domain.Product{}, &domain.ValidationError{Fields: map[string]string{"category_id": "does not exist"}})
			rec := do("POST", "/api/v1/products", adminToken, `{"name":"X","material":"silk","style":"square",
				"base_price":"1","category_id":"`+uuid.NewString()+`"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(ContainSubstring(`"category_id":"does not exist"`))
		})
	})

	Describe("PATCH /api/v1/products/{id}", func() {
		It("distinguishes omitted fields from explicit nulls", func() {
			catalog.EXPECT().UpdateProduct(gomock.Any(), gomock.Any(), product.ID, gomock.Any()).DoAndReturn(
				func(_ any, _ domain.Principal, _ uuid.UUID, in service.UpdateProductInput) (domain.Product, error) {
					Expect(in.CategoryID.Clear()).To(BeTrue()) // "category_id": null
					Expect(in.ImageURL.Set).To(BeFalse())      // omitted
					Expect(in.LengthCm.Set).To(BeTrue())
					Expect(*in.LengthCm.Value).To(Equal(120))
					Expect(*in.IsActive).To(BeTrue())
					Expect(in.Name).To(BeNil())
					return product, nil
				})
			rec := do("PATCH", "/api/v1/products/"+product.ID.String(), adminToken,
				`{"category_id":null,"length_cm":120,"is_active":true}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
		})

		It("validates optional fields when present", func() {
			rec := do("PATCH", "/api/v1/products/"+product.ID.String(), adminToken,
				`{"width_cm":5000,"base_price":"abc"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusBadRequest)) // "abc" is not a number
			rec = do("PATCH", "/api/v1/products/"+product.ID.String(), adminToken, `{"width_cm":5000,"name":""}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(ContainSubstring(`"width_cm":"must be between 1 and 1000"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"name":"is required"`))
		})
	})

	Describe("DELETE /api/v1/products/{id}", func() {
		It("archives with 204", func() {
			catalog.EXPECT().ArchiveProduct(gomock.Any(), gomock.Any(), product.ID).Return(nil)
			Expect(do("DELETE", "/api/v1/products/"+product.ID.String(), adminToken, "").Result()).
				To(HaveHTTPStatus(http.StatusNoContent))
		})
	})

	Describe("POST /api/v1/products/{id}/variants", func() {
		It("creates a colour: 201 + Location to /variants/{id}", func() {
			catalog.EXPECT().CreateVariant(gomock.Any(), gomock.Any(), product.ID, service.CreateVariantInput{
				ColourName: "Dusty Rose", ColourHex: "#D8A7A7", SKU: "CHF-SQ-DROSE",
			}).Return(stock, nil)
			rec := do("POST", "/api/v1/products/"+product.ID.String()+"/variants", adminToken,
				`{"colour_name":"Dusty Rose","colour_hex":"#D8A7A7","sku":"CHF-SQ-DROSE"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusCreated))
			Expect(rec.Header().Get("Location")).To(Equal("/api/v1/variants/" + stock.VariantID.String()))
			Expect(rec.Body.String()).To(ContainSubstring(`"stock_value":"76.50"`)) // admin
		})

		It("validates colour, SKU and barcode formats", func() {
			rec := do("POST", "/api/v1/products/"+product.ID.String()+"/variants", adminToken,
				`{"colour_name":"","colour_hex":"pink","sku":"BAD SKU!","barcode":"12-34","reorder_level":-1,"price_override":"-2"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"validation_failed","message":"one or more fields are invalid","details":{
				"colour_name":"is required",
				"colour_hex":"must be a hex colour like #D8A7A7",
				"sku":"must contain only letters, digits and dashes",
				"barcode":"must contain only letters and digits",
				"reorder_level":"must be at least 0",
				"price_override":"must not be negative"}}}`))
		})

		It("returns 409 with a specific code for duplicates", func() {
			catalog.EXPECT().CreateVariant(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
				Return(domain.VariantStock{}, &domain.ConflictError{Code: "sku_taken", Message: "another colour already uses this SKU"})
			rec := do("POST", "/api/v1/products/"+product.ID.String()+"/variants", adminToken,
				`{"colour_name":"Black","colour_hex":"#000000","sku":"CHF-SQ-DROSE"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusConflict))
			Expect(rec.Body.String()).To(ContainSubstring(`"code":"sku_taken"`))
		})
	})

	Describe("GET /api/v1/variants (barcode scan)", func() {
		It("looks a colour up by barcode", func() {
			barcode := "5012345000015"
			catalog.EXPECT().ListVariants(gomock.Any(), domain.VariantFilter{Barcode: &barcode}, gomock.Any()).
				Return([]domain.Variant{{ID: stock.VariantID, ProductID: product.ID, ProductName: product.Name,
					ProductIsActive: true, ColourName: "Dusty Rose", ColourHex: "#D8A7A7", SKU: "CHF-SQ-DROSE",
					Barcode: barcode, UnitPrice: dec("12.99"), QuantityOnHand: 17, ReorderLevel: 5,
					CreatedAt: ts, UpdatedAt: ts}}, 1, nil)
			rec := do("GET", "/api/v1/variants?barcode=5012345000015", staffToken, "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(`{"data":[{
				"id":"44444444-4444-4444-4444-444444444444","product_id":"33333333-3333-3333-3333-333333333333",
				"product_name":"Premium Chiffon Square","product_is_active":true,
				"colour_name":"Dusty Rose","colour_hex":"#D8A7A7","sku":"CHF-SQ-DROSE","barcode":"5012345000015",
				"price_override":null,"unit_price":"12.99","units_left":17,"reorder_level":5,"is_low_stock":false,
				"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:04:05Z"}],
				"meta":{"page":1,"limit":20,"total":1}}`))
		})
	})

	Describe("PATCH /api/v1/variants/{id}", func() {
		It("clears the price override with null", func() {
			catalog.EXPECT().UpdateVariant(gomock.Any(), gomock.Any(), stock.VariantID, gomock.Any()).DoAndReturn(
				func(_ any, _ domain.Principal, _ uuid.UUID, in service.UpdateVariantInput) (domain.VariantStock, error) {
					Expect(in.PriceOverride.Clear()).To(BeTrue())
					return stock, nil
				})
			rec := do("PATCH", "/api/v1/variants/"+stock.VariantID.String(), adminToken, `{"price_override":null}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
		})
	})

	Describe("DELETE /api/v1/variants/{id}", func() {
		It("returns 409 variant_has_history when stock history exists", func() {
			catalog.EXPECT().DeleteVariant(gomock.Any(), gomock.Any(), stock.VariantID).
				Return(&domain.ConflictError{Code: "variant_has_history", Message: "this colour has stock history and cannot be deleted"})
			rec := do("DELETE", "/api/v1/variants/"+stock.VariantID.String(), adminToken, "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusConflict))
			Expect(rec.Body.String()).To(ContainSubstring("variant_has_history"))
		})
	})
})
