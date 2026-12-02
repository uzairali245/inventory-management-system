package repository_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

// Reports over a small, fully known dataset with back-dated movements.
var _ = Describe("ReportRepo", Ordered, Label("integration"), func() {
	var (
		reports  *repository.ReportRepo
		catalog  *repository.CatalogRepo
		rose     domain.Variant // Chiffon / Dusty Rose: 12.99, cost 4.50, reorder 5
		black    domain.Variant // Chiffon / Black
		archived domain.Variant // archived product's colour
	)
	dec := decimal.RequireFromString
	now := time.Now()
	daysAgo := func(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }

	// move inserts a back-dated ledger row (the API always uses now()).
	move := func(ctx context.Context, v domain.Variant, typ string, qty int, price string, at time.Time) {
		var p *decimal.Decimal
		if price != "" {
			d := dec(price)
			p = &d
		}
		_, err := pool.Exec(ctx, `INSERT INTO stock_movements (variant_id, type, quantity, unit_price, created_at)
		                          VALUES ($1, $2, $3, $4, $5)`, v.ID, typ, qty, p, at)
		Expect(err).NotTo(HaveOccurred())
	}

	BeforeAll(func(ctx SpecContext) {
		migrateUp()
		truncateAll(ctx)
		reports = repository.NewReportRepo(pool)
		catalog = repository.NewCatalogRepo(pool)

		chiffon, err := catalog.CreateProduct(ctx, domain.Product{Name: "Chiffon", Material: "chiffon", Style: "square",
			BasePrice: dec("12.99"), CostPrice: dec("4.50")})
		Expect(err).NotTo(HaveOccurred())
		old, err := catalog.CreateProduct(ctx, domain.Product{Name: "Old Design", Material: "silk", Style: "square",
			BasePrice: dec("30"), CostPrice: dec("10")})
		Expect(err).NotTo(HaveOccurred())

		mk := func(p domain.Product, colour, sku, barcode string, reorder int) domain.Variant {
			v, err := catalog.CreateVariant(ctx, domain.Variant{ProductID: p.ID, ColourName: colour, ColourHex: "#000000",
				SKU: sku, Barcode: barcode, ReorderLevel: reorder})
			Expect(err).NotTo(HaveOccurred())
			return v
		}
		rose = mk(chiffon, "Dusty Rose", "CHF-ROSE", "ROSE0001", 5)
		black = mk(chiffon, "Black", "CHF-BLACK", "BLACK0001", 5)
		archived = mk(old, "Gold", "OLD-GOLD", "GOLD0001", 5)

		// Dusty Rose: 20 in; sold 3 (3d ago), 6 (20d ago), 5 (40d ago); 1 returned (2d ago) → 7 left (low? no, 7 > 5)
		move(ctx, rose, "restock", 20, "", daysAgo(45))
		move(ctx, rose, "sale", -5, "12.99", daysAgo(40))
		move(ctx, rose, "sale", -6, "12.99", daysAgo(20))
		move(ctx, rose, "sale", -3, "12.99", daysAgo(3))
		move(ctx, rose, "return", 1, "12.99", daysAgo(2))
		// Black: 4 in; 2 sold and 2 returned 10d ago (net zero) → 4 left (low: 4 <= 5)
		move(ctx, black, "restock", 4, "", daysAgo(45))
		move(ctx, black, "sale", -2, "12.99", daysAgo(10))
		move(ctx, black, "return", 2, "12.99", daysAgo(10))
		// Archived Gold: 1 in, 0 sold → low, but its product is archived
		move(ctx, archived, "restock", 1, "", daysAgo(45))
		_, err = pool.Exec(ctx, `UPDATE product_variants v SET quantity_on_hand = s.total
			FROM (SELECT variant_id, SUM(quantity)::int total FROM stock_movements GROUP BY variant_id) s
			WHERE s.variant_id = v.id`)
		Expect(err).NotTo(HaveOccurred())
		Expect(catalog.ArchiveProduct(ctx, old.ID)).To(Succeed())
	})

	It("summarises active stock and rolling, net-of-returns sales", func(ctx SpecContext) {
		s, err := reports.Summary(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(s.SKUCount).To(Equal(2))                    // archived Gold excluded
		Expect(s.UnitsInStock).To(Equal(11))               // 7 + 4
		Expect(s.StockValue.String()).To(Equal("49.5"))    // 11 × 4.50
		Expect(s.RetailValue.String()).To(Equal("142.89")) // 11 × 12.99
		Expect(s.LowStockCount).To(Equal(1))               // Black
		Expect(s.OutOfStockCount).To(BeZero())
		Expect(s.UnitsSold7d).To(Equal(2))  // 3 sold − 1 returned
		Expect(s.UnitsSold30d).To(Equal(8)) // 6 + 3 − 1 + (2 − 2)
		Expect(s.Revenue7d.String()).To(Equal("25.98"))
		Expect(s.Revenue30d.String()).To(Equal("103.92"))
	})

	It("lists low-stock colours of active products with 30-day net sales", func(ctx SpecContext) {
		items, err := reports.LowStock(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(HaveLen(1))
		Expect(items[0].SKU).To(Equal("CHF-BLACK"))
		Expect(items[0].ProductName).To(Equal("Chiffon"))
		Expect(items[0].UnitsSold30d).To(BeZero()) // 2 sold, 2 returned
	})

	It("ranks top sellers net of returns, skipping net-zero rows and old sales", func(ctx SpecContext) {
		colours, err := reports.TopColours(ctx, daysAgo(30), 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(colours).To(HaveLen(1)) // Black nets to zero
		Expect(colours[0].SKU).To(Equal("CHF-ROSE"))
		Expect(colours[0].UnitsSold).To(Equal(8)) // 6 + 3 − 1 (the 40-day sale is outside the window)
		Expect(colours[0].Revenue.String()).To(Equal("103.92"))

		products, err := reports.TopProducts(ctx, daysAgo(365), 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(products).To(HaveLen(1))
		Expect(products[0].ProductName).To(Equal("Chiffon"))
		Expect(products[0].UnitsSold).To(Equal(13)) // 5 + 6 + 3 − 1
	})

	It("returns a zero-filled daily series ending today (UTC)", func(ctx SpecContext) {
		today := now.UTC().Truncate(24 * time.Hour)
		days, err := reports.DailySales(ctx, today.AddDate(0, 0, -6))
		Expect(err).NotTo(HaveOccurred())
		Expect(days).To(HaveLen(7))
		Expect(days[0].Day.Equal(today.AddDate(0, 0, -6))).To(BeTrue(), days[0].Day.String())
		Expect(days[6].Day.Equal(today)).To(BeTrue(), days[6].Day.String())

		total, revenue := 0, decimal.Zero
		for _, d := range days {
			total += d.UnitsSold
			revenue = revenue.Add(d.Revenue)
		}
		Expect(total).To(Equal(2)) // 3 sold − 1 returned within the week
		Expect(revenue.String()).To(Equal("25.98"))
	})

	It("ignores a brand-new database gracefully", func(ctx SpecContext) {
		truncateAll(ctx)
		s, err := reports.Summary(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(s.SKUCount).To(BeZero())
		Expect(s.Revenue30d.IsZero()).To(BeTrue())
		items, err := reports.LowStock(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(items).To(BeEmpty())
	})
})
