package repository_test

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

func ptr[T any](v T) *T { return &v }

// pgCode extracts the SQLSTATE from a Postgres error.
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const (
	checkViolation      = "23514"
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	restrictViolation   = "23001"
)

var _ = Describe("Schema & queries", Ordered, Label("integration"), func() {
	BeforeAll(func() {
		migrateUp()
	})

	Describe("migrations", func() {
		It("roll all the way down and back up cleanly", func(ctx SpecContext) {
			migrateDownAll()
			var n int
			Expect(pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename <> 'schema_migrations'`).Scan(&n)).To(Succeed())
			Expect(n).To(BeZero())

			migrateUp()
			pool.Reset()
			Expect(pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename <> 'schema_migrations'`).Scan(&n)).To(Succeed())
			Expect(n).To(Equal(6))
		})
	})

	Describe("seed data", func() {
		BeforeEach(func(ctx SpecContext) { truncateAll(ctx) })

		It("loads demo users, 6 designs, 34 colours and a consistent ledger", func(ctx SpecContext) {
			runSeed(ctx)
			runSeed(ctx) // idempotent

			Expect(q.CountUsers(ctx)).To(BeEquivalentTo(2))
			admin, err := q.GetUserByEmail(ctx, "ADMIN@example.com") // citext: case-insensitive
			Expect(err).NotTo(HaveOccurred())
			Expect(admin.Role).To(Equal("admin"))

			Expect(q.CountProducts(ctx, dbgen.CountProductsParams{})).To(BeEquivalentTo(6))
			Expect(q.CountVariants(ctx, dbgen.CountVariantsParams{})).To(BeEquivalentTo(34))

			var inconsistent int
			Expect(pool.QueryRow(ctx, `
				SELECT count(*) FROM variant_stock_summary
				WHERE units_left <> units_received - units_sold - units_damaged + units_adjusted`).Scan(&inconsistent)).To(Succeed())
			Expect(inconsistent).To(BeZero())

			summary, err := q.ReportSummary(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(summary.SkuCount).To(BeEquivalentTo(34))
			Expect(summary.UnitsInStock).To(BeNumerically(">", 0))
			Expect(summary.LowStockCount).To(BeNumerically(">", 0))
			Expect(summary.UnitsSold7d).To(BeNumerically(">", 0))
			Expect(summary.Revenue30d.GreaterThan(summary.Revenue7d)).To(BeTrue())
		})
	})

	Describe("stock ledger", func() {
		var (
			user    dbgen.User
			product dbgen.Product
			variant dbgen.ProductVariant
		)

		BeforeEach(func(ctx SpecContext) {
			truncateAll(ctx)
			var err error
			user, err = q.CreateUser(ctx, dbgen.CreateUserParams{
				Email: "staff@test.local", PasswordHash: "x", Name: "Staff", Role: "staff",
			})
			Expect(err).NotTo(HaveOccurred())
			product, err = q.CreateProduct(ctx, dbgen.CreateProductParams{
				Name: "Premium Chiffon Square", Material: "chiffon", Style: "square",
				BasePrice: decimal.RequireFromString("12.99"), CostPrice: decimal.RequireFromString("4.50"),
			})
			Expect(err).NotTo(HaveOccurred())
			variant, err = q.CreateVariant(ctx, dbgen.CreateVariantParams{
				ProductID: product.ID, ColourName: "Dusty Rose", ColourHex: "#D8A7A7",
				Sku: "CHF-SQ-DROSE", Barcode: "5012345000015", ReorderLevel: 5,
			})
			Expect(err).NotTo(HaveOccurred())
		})

		// move writes a movement and updates the cached on-hand quantity in one
		// transaction, exactly as the stock service will.
		move := func(ctx SpecContext, typ string, qty int32, price *string) error {
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				qtx := q.WithTx(tx)
				if _, err := qtx.GetVariantForUpdate(ctx, variant.ID); err != nil {
					return err
				}
				p := decimal.NullDecimal{}
				if price != nil {
					p = decimal.NewNullDecimal(decimal.RequireFromString(*price))
				}
				if _, err := qtx.CreateMovement(ctx, dbgen.CreateMovementParams{
					VariantID: variant.ID, UserID: &user.ID, Type: typ, Quantity: qty, UnitPrice: p,
				}); err != nil {
					return err
				}
				_, err := qtx.AdjustVariantQuantity(ctx, dbgen.AdjustVariantQuantityParams{ID: variant.ID, Delta: qty})
				return err
			})
		}

		It("reports received 20 / sold 3 / left 17 after a restock and a sale", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 20, nil)).To(Succeed())
			Expect(move(ctx, "sale", -3, ptr("12.99"))).To(Succeed())

			s, err := q.GetVariantStockSummary(ctx, variant.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(s.UnitsReceived).To(BeEquivalentTo(20))
			Expect(s.UnitsSold).To(BeEquivalentTo(3))
			Expect(s.UnitsLeft).To(BeEquivalentTo(17))
			Expect(s.Revenue.String()).To(Equal("38.97"))
			Expect(s.StockValue.String()).To(Equal("76.5")) // 17 × 4.50
			Expect(s.UnitPrice.String()).To(Equal("12.99"))
		})

		It("nets returns out of units sold and revenue", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 10, nil)).To(Succeed())
			Expect(move(ctx, "sale", -2, ptr("12.99"))).To(Succeed())
			Expect(move(ctx, "return", 1, ptr("12.99"))).To(Succeed())

			s, err := q.GetVariantStockSummary(ctx, variant.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(s.UnitsSold).To(BeEquivalentTo(1))
			Expect(s.UnitsReturned).To(BeEquivalentTo(1))
			Expect(s.UnitsLeft).To(BeEquivalentTo(9))
			Expect(s.Revenue.String()).To(Equal("12.99"))
		})

		It("refuses to let stock go negative (oversell)", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 2, nil)).To(Succeed())
			err := move(ctx, "sale", -3, ptr("12.99"))
			Expect(pgCode(err)).To(Equal(checkViolation))

			// The whole transaction rolled back: no orphan sale in the ledger.
			s, _ := q.GetVariantStockSummary(ctx, variant.ID)
			Expect(s.UnitsLeft).To(BeEquivalentTo(2))
			Expect(s.UnitsSold).To(BeZero())
		})

		DescribeTable("rejects movements whose sign or price does not match the type",
			func(ctx SpecContext, typ string, qty int32, price *string) {
				Expect(pgCode(move(ctx, typ, qty, price))).To(Equal(checkViolation))
			},
			Entry("positive sale", "sale", int32(2), ptr("12.99")),
			Entry("negative restock", "restock", int32(-2), nil),
			Entry("positive damaged", "damaged", int32(1), nil),
			Entry("zero adjustment", "adjustment", int32(0), nil),
			Entry("sale without a price", "sale", int32(-1), nil),
			Entry("return without a price", "return", int32(1), nil),
		)

		It("is append-only: movements cannot be updated or deleted", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 5, nil)).To(Succeed())
			_, err := pool.Exec(ctx, `UPDATE stock_movements SET quantity = 50`)
			Expect(pgCode(err)).To(Equal(restrictViolation))
			_, err = pool.Exec(ctx, `DELETE FROM stock_movements`)
			Expect(pgCode(err)).To(Equal(restrictViolation))
		})

		It("keeps history when the acting user is deleted", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 5, nil)).To(Succeed())
			Expect(q.DeleteUser(ctx, user.ID)).To(BeEquivalentTo(1))

			page, err := q.ListMovements(ctx, dbgen.ListMovementsParams{Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(page).To(HaveLen(1))
			Expect(page[0].UserID).To(BeNil())
			Expect(page[0].UserName).To(BeNil())
		})

		It("blocks deleting a colour that has stock history", func(ctx SpecContext) {
			Expect(move(ctx, "restock", 5, nil)).To(Succeed())
			_, err := q.DeleteVariant(ctx, variant.ID)
			Expect(pgCode(err)).To(Equal(foreignKeyViolation))
		})

		It("finds a colour by barcode (scan lookup)", func(ctx SpecContext) {
			found, err := q.ListVariants(ctx, dbgen.ListVariantsParams{Barcode: ptr("5012345000015"), Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(HaveLen(1))
			Expect(found[0].ID).To(Equal(variant.ID))

			none, err := q.ListVariants(ctx, dbgen.ListVariantsParams{Barcode: ptr("0000000000000"), Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(none).To(BeEmpty())
		})

		It("enforces unique barcodes and SKUs", func(ctx SpecContext) {
			_, err := q.CreateVariant(ctx, dbgen.CreateVariantParams{
				ProductID: product.ID, ColourName: "Black", ColourHex: "#000000",
				Sku: "CHF-SQ-BLACK", Barcode: "5012345000015", ReorderLevel: 5,
			})
			Expect(pgCode(err)).To(Equal(uniqueViolation))
		})
	})

	Describe("catalogue queries", func() {
		BeforeEach(func(ctx SpecContext) {
			truncateAll(ctx)
			runSeed(ctx)
		})

		It("searches product names, tolerating typos", func(ctx SpecContext) {
			rows, err := q.ListProducts(ctx, dbgen.ListProductsParams{Search: ptr("chifon"), Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).NotTo(BeEmpty())
			Expect(rows[0].Name).To(Equal("Premium Chiffon Square"))
		})

		It("filters by material and style, and paginates with a matching count", func(ctx SpecContext) {
			params := dbgen.ListProductsParams{Material: ptr("jersey"), Sort: "name", Lim: 1}
			first, err := q.ListProducts(ctx, params)
			Expect(err).NotTo(HaveOccurred())
			Expect(first).To(HaveLen(1))
			Expect(first[0].Name).To(Equal("Everyday Jersey"))

			params.Off = 1
			second, _ := q.ListProducts(ctx, params)
			Expect(second).To(HaveLen(1))
			Expect(second[0].Name).To(Equal("Sport Instant Hijab"))

			Expect(q.CountProducts(ctx, dbgen.CountProductsParams{Material: ptr("jersey")})).To(BeEquivalentTo(2))

			instant, _ := q.ListProducts(ctx, dbgen.ListProductsParams{Material: ptr("jersey"), Style: ptr("instant"), Lim: 10})
			Expect(instant).To(HaveLen(1))
		})

		It("sorts by price descending", func(ctx SpecContext) {
			rows, err := q.ListProducts(ctx, dbgen.ListProductsParams{Sort: "-base_price", Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(rows[0].Name).To(Equal("Satin Occasion Wrap"))
			Expect(rows[len(rows)-1].Name).To(Equal("Cotton Tube Underscarf"))
		})

		It("returns per-product stock aggregates and a low-stock filter", func(ctx SpecContext) {
			all, _ := q.ListProducts(ctx, dbgen.ListProductsParams{Lim: 10})
			for _, p := range all {
				Expect(p.VariantCount).To(BeNumerically(">=", 5))
			}

			low, err := q.ListProducts(ctx, dbgen.ListProductsParams{LowStockOnly: true, Lim: 10})
			Expect(err).NotTo(HaveOccurred())
			Expect(low).NotTo(BeEmpty())
			for _, p := range low {
				Expect(p.HasLowStock).To(BeTrue())
			}
		})

		It("batch-loads variants for a page of products", func(ctx SpecContext) {
			page, _ := q.ListProducts(ctx, dbgen.ListProductsParams{Sort: "name", Lim: 2})
			ids := []uuid.UUID{page[0].ID, page[1].ID}
			vs, err := q.ListVariantsByProductIDs(ctx, ids)
			Expect(err).NotTo(HaveOccurred())
			Expect(len(vs)).To(BeEquivalentTo(page[0].VariantCount + page[1].VariantCount))
		})

		It("applies partial product updates and soft deletes", func(ctx SpecContext) {
			p, _ := q.ListProducts(ctx, dbgen.ListProductsParams{Search: ptr("Everyday Jersey"), Lim: 1})
			updated, err := q.UpdateProduct(ctx, dbgen.UpdateProductParams{
				ID: p[0].ID, BasePrice: decimal.NewNullDecimal(decimal.RequireFromString("10.49")),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.BasePrice.String()).To(Equal("10.49"))
			Expect(updated.Name).To(Equal("Everyday Jersey")) // untouched
			Expect(updated.UpdatedAt).To(BeTemporally(">", updated.CreatedAt))

			Expect(q.SoftDeleteProduct(ctx, p[0].ID)).To(BeEquivalentTo(1))
			Expect(q.SoftDeleteProduct(ctx, p[0].ID)).To(BeEquivalentTo(0))
			Expect(q.CountProducts(ctx, dbgen.CountProductsParams{IsActive: ptr(true)})).To(BeEquivalentTo(5))
		})
	})

	Describe("reports", func() {
		BeforeEach(func(ctx SpecContext) {
			truncateAll(ctx)
			runSeed(ctx)
		})

		It("lists low-stock colours, most urgent first", func(ctx SpecContext) {
			rows, err := q.ReportLowStock(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(rows).NotTo(BeEmpty())
			for _, r := range rows {
				Expect(r.UnitsLeft).To(BeNumerically("<=", r.ReorderLevel))
			}
		})

		It("ranks top-selling colours and products", func(ctx SpecContext) {
			since := time.Now().AddDate(0, 0, -30)
			colours, err := q.ReportTopSellingColours(ctx, dbgen.ReportTopSellingColoursParams{Since: since, Lim: 5})
			Expect(err).NotTo(HaveOccurred())
			Expect(colours).To(HaveLen(5))
			Expect(colours[0].UnitsSold).To(BeNumerically(">=", colours[4].UnitsSold))

			products, err := q.ReportTopSellingProducts(ctx, dbgen.ReportTopSellingProductsParams{Since: since, Lim: 3})
			Expect(err).NotTo(HaveOccurred())
			Expect(products).To(HaveLen(3))
		})

		It("returns a zero-filled daily sales series", func(ctx SpecContext) {
			days, err := q.ReportDailySales(ctx, time.Now().AddDate(0, 0, -13))
			Expect(err).NotTo(HaveOccurred())
			Expect(days).To(HaveLen(14))
			total := int32(0)
			for _, d := range days {
				total += d.UnitsSold
			}
			Expect(total).To(BeNumerically(">", 0))
		})
	})
})
