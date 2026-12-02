package service_test

import (
	"context"
	"errors"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/service/mocks"
)

var _ = Describe("CatalogService", func() {
	var (
		ctrl    *gomock.Controller
		repo    *mocks.MockCatalogRepository
		svc     *service.CatalogService
		ctx     context.Context
		admin   domain.Principal
		staff   domain.Principal
		product domain.Product
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		repo = mocks.NewMockCatalogRepository(ctrl)
		svc = service.NewCatalogService(repo)
		ctx = context.Background()
		admin = domain.Principal{UserID: uuid.New(), Role: domain.RoleAdmin}
		staff = domain.Principal{UserID: uuid.New(), Role: domain.RoleStaff}
		product = domain.Product{ID: uuid.New(), Name: "Premium Chiffon Square", IsActive: true}
	})

	Describe("writes are admin-only", func() {
		It("rejects staff for every write without touching the repository", func() {
			id := uuid.New()
			_, err := svc.CreateCategory(ctx, staff, "X")
			Expect(err).To(MatchError(domain.ErrForbidden))
			_, err = svc.RenameCategory(ctx, staff, id, "X")
			Expect(err).To(MatchError(domain.ErrForbidden))
			Expect(svc.DeleteCategory(ctx, staff, id)).To(MatchError(domain.ErrForbidden))
			_, err = svc.CreateProduct(ctx, staff, service.CreateProductInput{})
			Expect(err).To(MatchError(domain.ErrForbidden))
			_, err = svc.UpdateProduct(ctx, staff, id, service.UpdateProductInput{})
			Expect(err).To(MatchError(domain.ErrForbidden))
			Expect(svc.ArchiveProduct(ctx, staff, id)).To(MatchError(domain.ErrForbidden))
			_, err = svc.CreateVariant(ctx, staff, id, service.CreateVariantInput{})
			Expect(err).To(MatchError(domain.ErrForbidden))
			_, err = svc.UpdateVariant(ctx, staff, id, service.UpdateVariantInput{})
			Expect(err).To(MatchError(domain.ErrForbidden))
			Expect(svc.DeleteVariant(ctx, staff, id)).To(MatchError(domain.ErrForbidden))
		})
	})

	Describe("ListProducts", func() {
		It("defaults to active products", func() {
			repo.EXPECT().ListProducts(ctx, domain.ProductFilter{Status: domain.ProductStatusActive}, gomock.Any()).
				Return(nil, 0, nil)
			_, _, err := svc.ListProducts(ctx, domain.ProductFilter{}, domain.Page{Page: 1, Limit: 20})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("GetProduct", func() {
		It("embeds every colour's stock", func() {
			stock := []domain.VariantStock{{VariantID: uuid.New(), UnitsLeft: 17, UnitsReceived: 20, UnitsSold: 3}}
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			repo.EXPECT().ProductStock(ctx, product.ID).Return(stock, nil)
			d, err := svc.GetProduct(ctx, product.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(d.Variants).To(Equal(stock))
		})

		It("returns not found", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(domain.Product{}, domain.ErrNotFound)
			_, err := svc.GetProduct(ctx, product.ID)
			Expect(err).To(MatchError(domain.ErrNotFound))
		})
	})

	Describe("CreateProduct", func() {
		It("trims text fields", func() {
			repo.EXPECT().CreateProduct(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, p domain.Product) (domain.Product, error) {
				Expect(p.Name).To(Equal("Modal Shawl"))
				Expect(p.Description).To(Equal("Soft"))
				return p, nil
			})
			_, err := svc.CreateProduct(ctx, admin, service.CreateProductInput{Name: "  Modal Shawl ", Description: " Soft "})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("CreateVariant", func() {
		created := domain.Variant{ID: uuid.New()}

		It("normalises SKU and colour, defaults the reorder level, and returns the stock view", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			repo.EXPECT().CreateVariant(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, v domain.Variant) (domain.Variant, error) {
				Expect(v.SKU).To(Equal("CHF-SQ-DROSE"))
				Expect(v.ColourHex).To(Equal("#D8A7A7"))
				Expect(v.ColourName).To(Equal("Dusty Rose"))
				Expect(v.ReorderLevel).To(Equal(service.DefaultReorderLevel))
				Expect(v.Barcode).To(Equal("5012345000015"))
				return created, nil
			})
			repo.EXPECT().GetVariantStock(ctx, created.ID).Return(domain.VariantStock{VariantID: created.ID}, nil)

			v, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{
				ColourName: " Dusty Rose ", ColourHex: "#d8a7a7", SKU: " chf-sq-drose", Barcode: "5012345000015",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(v.VariantID).To(Equal(created.ID))
		})

		It("rejects a 13-digit barcode with a wrong EAN-13 check digit", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			_, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{
				ColourName: "Black", ColourHex: "#000000", SKU: "CHF-SQ-BLK", Barcode: "5012345000016",
			})
			var verr *domain.ValidationError
			Expect(errors.As(err, &verr)).To(BeTrue())
			Expect(verr.Fields).To(HaveKeyWithValue("barcode", "invalid EAN-13 check digit"))
		})

		It("accepts non-EAN barcodes such as Code 128", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			repo.EXPECT().CreateVariant(ctx, gomock.Any()).Return(created, nil)
			repo.EXPECT().GetVariantStock(ctx, created.ID).Return(domain.VariantStock{}, nil)
			_, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{
				ColourName: "Black", ColourHex: "#000000", SKU: "CHF-SQ-BLK", Barcode: "HIJAB0042",
			})
			Expect(err).NotTo(HaveOccurred())
		})

		It("generates an in-store EAN-13 when no barcode is given, retrying on a clash", func() {
			codes := []string{"2001111111115", "2002222222220"}
			svc = svc.WithBarcodeGenerator(func() (string, error) {
				c := codes[0]
				codes = codes[1:]
				return c, nil
			})
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			gomock.InOrder(
				repo.EXPECT().CreateVariant(ctx, gomock.Any()).
					Return(domain.Variant{}, &domain.ConflictError{Code: "barcode_taken"}),
				repo.EXPECT().CreateVariant(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, v domain.Variant) (domain.Variant, error) {
					Expect(v.Barcode).To(Equal("2002222222220"))
					return created, nil
				}),
			)
			repo.EXPECT().GetVariantStock(ctx, created.ID).Return(domain.VariantStock{}, nil)
			_, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{
				ColourName: "Black", ColourHex: "#000000", SKU: "CHF-SQ-BLK",
			})
			Expect(err).NotTo(HaveOccurred())
		})

		It("does not retry when a supplied barcode is taken", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			repo.EXPECT().CreateVariant(ctx, gomock.Any()).Return(domain.Variant{}, &domain.ConflictError{Code: "barcode_taken"})
			_, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{
				ColourName: "Black", ColourHex: "#000000", SKU: "CHF-SQ-BLK", Barcode: "5012345000015",
			})
			Expect(err).To(MatchError(domain.ErrConflict))
		})

		It("refuses new colours on an archived product", func() {
			product.IsActive = false
			repo.EXPECT().GetProduct(ctx, product.ID).Return(product, nil)
			_, err := svc.CreateVariant(ctx, admin, product.ID, service.CreateVariantInput{})
			Expect(err).To(MatchError(domain.ErrConflict))
			Expect(err.(*domain.ConflictError).Code).To(Equal("product_archived"))
		})
	})

	Describe("UpdateVariant", func() {
		id := uuid.New()

		It("normalises fields and returns the stock view", func() {
			repo.EXPECT().UpdateVariant(ctx, id, gomock.Any()).DoAndReturn(
				func(_ context.Context, _ uuid.UUID, u service.UpdateVariantInput) (domain.Variant, error) {
					Expect(*u.SKU).To(Equal("NEW-SKU"))
					Expect(*u.ColourHex).To(Equal("#ABCDEF"))
					Expect(u.PriceOverride.Clear()).To(BeTrue())
					return domain.Variant{ID: id}, nil
				})
			repo.EXPECT().GetVariantStock(ctx, id).Return(domain.VariantStock{VariantID: id, UnitPrice: decimal.NewFromInt(12)}, nil)
			sku, hex := "new-sku", "#abcdef"
			v, err := svc.UpdateVariant(ctx, admin, id, service.UpdateVariantInput{
				SKU: &sku, ColourHex: &hex, PriceOverride: domain.Optional[decimal.Decimal]{Set: true},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(v.VariantID).To(Equal(id))
		})

		It("validates a changed barcode", func() {
			bad := "5012345000016"
			_, err := svc.UpdateVariant(ctx, admin, id, service.UpdateVariantInput{Barcode: &bad})
			var verr *domain.ValidationError
			Expect(errors.As(err, &verr)).To(BeTrue())
		})
	})

	Describe("ProductVariants", func() {
		It("returns 404 for an unknown product instead of an empty list", func() {
			repo.EXPECT().GetProduct(ctx, product.ID).Return(domain.Product{}, domain.ErrNotFound)
			_, err := svc.ProductVariants(ctx, product.ID)
			Expect(err).To(MatchError(domain.ErrNotFound))
		})
	})

	Describe("ListVariants", func() {
		It("normalises the SKU filter", func() {
			sku := " chf-sq-drose "
			repo.EXPECT().ListVariants(ctx, gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, f domain.VariantFilter, _ domain.Page) ([]domain.Variant, int, error) {
					Expect(*f.SKU).To(Equal("CHF-SQ-DROSE"))
					return nil, 0, nil
				})
			_, _, err := svc.ListVariants(ctx, domain.VariantFilter{SKU: &sku}, domain.Page{Page: 1, Limit: 20})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
