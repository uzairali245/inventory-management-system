package repository_test

import (
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

var _ = Describe("CatalogRepo", Ordered, Label("integration"), func() {
	var (
		repo    *repository.CatalogRepo
		cat     domain.Category
		product domain.Product
		variant domain.Variant
	)
	dec := decimal.RequireFromString
	page := domain.Page{Page: 1, Limit: 50}

	BeforeAll(func() {
		migrateUp()
		repo = repository.NewCatalogRepo(pool)
	})

	BeforeEach(func(ctx SpecContext) {
		truncateAll(ctx)
		var err error
		cat, err = repo.CreateCategory(ctx, "Everyday")
		Expect(err).NotTo(HaveOccurred())
		length := 115
		product, err = repo.CreateProduct(ctx, domain.Product{
			Name: "Premium Chiffon Square", CategoryID: &cat.ID, Material: "chiffon", Style: "square",
			LengthCm: &length, BasePrice: dec("12.99"), CostPrice: dec("4.50"),
		})
		Expect(err).NotTo(HaveOccurred())
		variant, err = repo.CreateVariant(ctx, domain.Variant{
			ProductID: product.ID, ColourName: "Dusty Rose", ColourHex: "#D8A7A7",
			SKU: "CHF-SQ-DROSE", Barcode: "5012345000015", ReorderLevel: 5,
		})
		Expect(err).NotTo(HaveOccurred())
	})

	Describe("categories", func() {
		It("rejects duplicate names (case-insensitive) with category_exists", func(ctx SpecContext) {
			_, err := repo.CreateCategory(ctx, "everyday")
			Expect(err).To(MatchError(domain.ErrConflict))
			Expect(err.(*domain.ConflictError).Code).To(Equal("category_exists"))
		})

		It("leaves products uncategorised when a category is deleted", func(ctx SpecContext) {
			Expect(repo.DeleteCategory(ctx, cat.ID)).To(Succeed())
			p, err := repo.GetProduct(ctx, product.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.CategoryID).To(BeNil())
			Expect(repo.DeleteCategory(ctx, cat.ID)).To(MatchError(domain.ErrNotFound))
		})
	})

	Describe("products", func() {
		It("returns the category name with the product", func(ctx SpecContext) {
			Expect(*product.CategoryName).To(Equal("Everyday"))
			Expect(*product.LengthCm).To(Equal(115))
		})

		It("maps an unknown category to a validation error", func(ctx SpecContext) {
			bogus := uuid.New()
			_, err := repo.CreateProduct(ctx, domain.Product{
				Name: "X", CategoryID: &bogus, Material: "silk", Style: "square", BasePrice: dec("1"),
			})
			var verr *domain.ValidationError
			Expect(err).To(BeAssignableToTypeOf(verr))
		})

		It("clears nullable fields only when asked", func(ctx SpecContext) {
			name := "Chiffon Square"
			p, err := repo.UpdateProduct(ctx, product.ID, repository.ProductUpdate{
				Name:       &name,
				CategoryID: domain.Optional[uuid.UUID]{Set: true}, // null
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(p.Name).To(Equal("Chiffon Square"))
			Expect(p.CategoryID).To(BeNil())
			Expect(*p.LengthCm).To(Equal(115)) // untouched

			p, err = repo.UpdateProduct(ctx, product.ID, repository.ProductUpdate{LengthCm: domain.Optional[int]{Set: true}})
			Expect(err).NotTo(HaveOccurred())
			Expect(p.LengthCm).To(BeNil())
		})

		It("archives, filters by status and restores", func(ctx SpecContext) {
			Expect(repo.ArchiveProduct(ctx, product.ID)).To(Succeed())
			Expect(repo.ArchiveProduct(ctx, product.ID)).To(Succeed()) // idempotent
			Expect(repo.ArchiveProduct(ctx, uuid.New())).To(MatchError(domain.ErrNotFound))

			_, active, _ := repo.ListProducts(ctx, domain.ProductFilter{Status: domain.ProductStatusActive, Sort: "name"}, page)
			_, archived, _ := repo.ListProducts(ctx, domain.ProductFilter{Status: domain.ProductStatusArchived, Sort: "name"}, page)
			_, all, _ := repo.ListProducts(ctx, domain.ProductFilter{Status: domain.ProductStatusAll, Sort: "name"}, page)
			Expect([]int{active, archived, all}).To(Equal([]int{0, 1, 1}))

			yes := true
			p, err := repo.UpdateProduct(ctx, product.ID, repository.ProductUpdate{IsActive: &yes})
			Expect(err).NotTo(HaveOccurred())
			Expect(p.IsActive).To(BeTrue())
		})

		It("lists products with their colours for swatches", func(ctx SpecContext) {
			items, total, err := repo.ListProducts(ctx, domain.ProductFilter{Status: domain.ProductStatusActive, Sort: "name"}, page)
			Expect(err).NotTo(HaveOccurred())
			Expect(total).To(Equal(1))
			Expect(items[0].Variants).To(HaveLen(1))
			Expect(items[0].Variants[0].ColourHex).To(Equal("#D8A7A7"))
			Expect(items[0].HasLowStock).To(BeTrue()) // 0 on hand <= reorder level 5
		})
	})

	Describe("variants", func() {
		DescribeTable("maps unique violations to specific conflict codes",
			func(ctx SpecContext, colour, sku, barcode, code string) {
				_, err := repo.CreateVariant(ctx, domain.Variant{
					ProductID: product.ID, ColourName: colour, ColourHex: "#000000", SKU: sku, Barcode: barcode, ReorderLevel: 5,
				})
				Expect(err).To(MatchError(domain.ErrConflict))
				Expect(err.(*domain.ConflictError).Code).To(Equal(code))
			},
			Entry("same SKU", "Black", "CHF-SQ-DROSE", "5012345000022", "sku_taken"),
			Entry("same barcode", "Black", "CHF-SQ-BLACK", "5012345000015", "barcode_taken"),
			Entry("same colour on the product", "Dusty Rose", "CHF-SQ-DR2", "5012345000022", "colour_exists"),
		)

		It("finds a colour by barcode with its product and effective price", func(ctx SpecContext) {
			bc := "5012345000015"
			vs, total, err := repo.ListVariants(ctx, domain.VariantFilter{Barcode: &bc}, page)
			Expect(err).NotTo(HaveOccurred())
			Expect(total).To(Equal(1))
			Expect(vs[0].ProductName).To(Equal("Premium Chiffon Square"))
			Expect(vs[0].UnitPrice.String()).To(Equal("12.99"))

			override := dec("14.50")
			_, err = repo.UpdateVariant(ctx, variant.ID, repository.VariantUpdate{
				PriceOverride: domain.Optional[decimal.Decimal]{Set: true, Value: &override},
			})
			Expect(err).NotTo(HaveOccurred())
			vs, _, _ = repo.ListVariants(ctx, domain.VariantFilter{Barcode: &bc}, page)
			Expect(vs[0].UnitPrice.String()).To(Equal("14.5"))

			// null clears the override: back to the base price.
			_, err = repo.UpdateVariant(ctx, variant.ID, repository.VariantUpdate{
				PriceOverride: domain.Optional[decimal.Decimal]{Set: true},
			})
			Expect(err).NotTo(HaveOccurred())
			s, _ := repo.GetVariantStock(ctx, variant.ID)
			Expect(s.PriceOverride).To(BeNil())
			Expect(s.UnitPrice.String()).To(Equal("12.99"))
			Expect(s.ProductName).To(Equal("Premium Chiffon Square"))
		})

		It("returns per-colour stock for the product detail", func(ctx SpecContext) {
			stock, err := repo.ProductStock(ctx, product.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(stock).To(HaveLen(1))
			Expect(stock[0].SKU).To(Equal("CHF-SQ-DROSE"))
			Expect(stock[0].CreatedAt).NotTo(BeZero())
		})

		It("deletes a colour without history, but not one with history", func(ctx SpecContext) {
			Expect(repo.DeleteVariant(ctx, variant.ID)).To(Succeed())
			Expect(repo.DeleteVariant(ctx, variant.ID)).To(MatchError(domain.ErrNotFound))

			v2, err := repo.CreateVariant(ctx, domain.Variant{
				ProductID: product.ID, ColourName: "Black", ColourHex: "#000000",
				SKU: "CHF-SQ-BLACK", Barcode: "5012345000022", ReorderLevel: 5,
			})
			Expect(err).NotTo(HaveOccurred())
			_, err = q.CreateMovement(ctx, dbgen.CreateMovementParams{VariantID: v2.ID, Type: "restock", Quantity: 5})
			Expect(err).NotTo(HaveOccurred())

			err = repo.DeleteVariant(ctx, v2.ID)
			Expect(err).To(MatchError(domain.ErrConflict))
			Expect(err.(*domain.ConflictError).Code).To(Equal("variant_has_history"))
		})
	})
})
