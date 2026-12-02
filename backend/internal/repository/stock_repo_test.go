package repository_test

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/shopspring/decimal"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// These specs drive the real StockService against the real StockRepo, so the
// row lock and transaction behaviour are what is under test.
var _ = Describe("Stock ledger (service + Postgres)", Ordered, Label("integration"), func() {
	var (
		svc     *service.StockService
		catalog *repository.CatalogRepo
		stock   *repository.StockRepo
		admin   domain.Principal
		staff   domain.Principal
		variant domain.Variant
	)

	BeforeAll(func() {
		migrateUp()
		stock = repository.NewStockRepo(pool)
		catalog = repository.NewCatalogRepo(pool)
		svc = service.NewStockService(stock)
	})

	BeforeEach(func(ctx SpecContext) {
		truncateAll(ctx)
		users := repository.NewUserRepo(pool)
		a, err := users.Create(ctx, domain.User{Email: "admin@test.local", PasswordHash: "x", Name: "Admin", Role: domain.RoleAdmin})
		Expect(err).NotTo(HaveOccurred())
		s, err := users.Create(ctx, domain.User{Email: "staff@test.local", PasswordHash: "x", Name: "Staff", Role: domain.RoleStaff})
		Expect(err).NotTo(HaveOccurred())
		admin = domain.Principal{UserID: a.ID, Role: domain.RoleAdmin}
		staff = domain.Principal{UserID: s.ID, Role: domain.RoleStaff}

		p, err := catalog.CreateProduct(ctx, domain.Product{
			Name: "Premium Chiffon Square", Material: "chiffon", Style: "square",
			BasePrice: decimal.RequireFromString("12.99"), CostPrice: decimal.RequireFromString("4.50"),
		})
		Expect(err).NotTo(HaveOccurred())
		variant, err = catalog.CreateVariant(ctx, domain.Variant{
			ProductID: p.ID, ColourName: "Dusty Rose", ColourHex: "#D8A7A7",
			SKU: "CHF-SQ-DROSE", Barcode: "5012345000015", ReorderLevel: 5,
		})
		Expect(err).NotTo(HaveOccurred())
	})

	byID := func() domain.VariantRef { return domain.VariantRef{ID: &variant.ID} }
	record := func(ctx SpecContext, who domain.Principal, t domain.MovementType, qty int) (service.MovementResult, error) {
		return svc.RecordMovement(ctx, who, service.RecordMovementInput{Ref: byID(), Type: t, Quantity: qty})
	}
	summary := func(ctx SpecContext) domain.VariantStock {
		s, err := catalog.GetVariantStock(ctx, variant.ID)
		Expect(err).NotTo(HaveOccurred())
		return s
	}

	It("restock 20, scan-sell 3 → received 20 / sold 3 / left 17", func(ctx SpecContext) {
		_, err := record(ctx, staff, domain.MovementRestock, 20)
		Expect(err).NotTo(HaveOccurred())

		bc := "5012345000015"
		res, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{
			Ref: domain.VariantRef{Barcode: &bc}, Type: domain.MovementSale, Quantity: 3,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Variant.QuantityOnHand).To(Equal(17))
		Expect(res.Movement.UnitPrice.String()).To(Equal("12.99"))
		Expect(res.Movement.Quantity).To(Equal(-3))

		s := summary(ctx)
		Expect([]int{s.UnitsReceived, s.UnitsSold, s.UnitsLeft}).To(Equal([]int{20, 3, 17}))
		Expect(s.Revenue.String()).To(Equal("38.97"))
	})

	It("rolls back completely when a sale would oversell", func(ctx SpecContext) {
		_, err := record(ctx, staff, domain.MovementRestock, 2)
		Expect(err).NotTo(HaveOccurred())
		_, err = record(ctx, staff, domain.MovementSale, 3)
		Expect(err).To(MatchError(domain.ErrConflict))

		s := summary(ctx)
		Expect(s.UnitsLeft).To(Equal(2))
		Expect(s.UnitsSold).To(BeZero())
		_, total, _ := stock.ListMovements(ctx, domain.MovementFilter{VariantID: &variant.ID}, domain.Page{Page: 1, Limit: 10})
		Expect(total).To(Equal(1)) // only the restock
	})

	It("limits returns to net units sold", func(ctx SpecContext) {
		_, _ = record(ctx, staff, domain.MovementRestock, 10)
		_, _ = record(ctx, staff, domain.MovementSale, 2)
		_, err := record(ctx, staff, domain.MovementReturn, 1)
		Expect(err).NotTo(HaveOccurred())
		_, err = record(ctx, staff, domain.MovementReturn, 2) // only 1 left to return
		Expect(err).To(MatchError(domain.ErrConflict))
		Expect(summary(ctx).UnitsLeft).To(Equal(9))
	})

	It("records adjustments and damage for admins", func(ctx SpecContext) {
		_, _ = record(ctx, admin, domain.MovementRestock, 10)
		_, err := record(ctx, admin, domain.MovementAdjustment, -2)
		Expect(err).NotTo(HaveOccurred())
		_, err = record(ctx, admin, domain.MovementDamaged, 1)
		Expect(err).NotTo(HaveOccurred())
		s := summary(ctx)
		Expect([]int{s.UnitsLeft, s.UnitsAdjusted, s.UnitsDamaged}).To(Equal([]int{7, -2, 1}))
	})

	It("rejects an unknown barcode", func(ctx SpecContext) {
		bc := "0000000000000"
		_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{
			Ref: domain.VariantRef{Barcode: &bc}, Type: domain.MovementSale, Quantity: 1,
		})
		var verr *domain.ValidationError
		Expect(errors.As(err, &verr)).To(BeTrue())
	})

	It("lists and fetches movements with colour, product and user names", func(ctx SpecContext) {
		res, _ := record(ctx, staff, domain.MovementRestock, 5)
		m, err := stock.GetMovement(ctx, res.Movement.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.ProductName).To(Equal("Premium Chiffon Square"))
		Expect(*m.UserName).To(Equal("Staff"))

		_, _ = record(ctx, staff, domain.MovementSale, 1)
		sale := domain.MovementSale
		sales, total, err := stock.ListMovements(ctx, domain.MovementFilter{Type: &sale}, domain.Page{Page: 1, Limit: 10})
		Expect(err).NotTo(HaveOccurred())
		Expect(total).To(Equal(1))
		Expect(sales[0].Quantity).To(Equal(-1))

		future := time.Now().Add(time.Hour)
		_, total, _ = stock.ListMovements(ctx, domain.MovementFilter{From: &future}, domain.Page{Page: 1, Limit: 10})
		Expect(total).To(BeZero())

		_, err = stock.GetMovement(ctx, uuid.New())
		Expect(err).To(MatchError(domain.ErrNotFound))
	})

	Describe("concurrency", func() {
		It("never oversells: 20 simultaneous single-unit sales of the last 5 units", func(ctx SpecContext) {
			_, err := record(ctx, admin, domain.MovementRestock, 5)
			Expect(err).NotTo(HaveOccurred())

			const buyers = 20
			var (
				wg        sync.WaitGroup
				start     = make(chan struct{})
				mu        sync.Mutex
				sold      int
				refused   int
				unexpectd []error
			)
			for range buyers {
				wg.Add(1)
				go func() {
					defer GinkgoRecover()
					defer wg.Done()
					<-start // release every buyer at once
					_, err := record(ctx, staff, domain.MovementSale, 1)
					mu.Lock()
					defer mu.Unlock()
					var serr *domain.InsufficientStockError
					switch {
					case err == nil:
						sold++
					case errors.As(err, &serr):
						refused++
					default:
						unexpectd = append(unexpectd, err)
					}
				}()
			}
			close(start)
			wg.Wait()

			Expect(unexpectd).To(BeEmpty())
			Expect(sold).To(Equal(5))
			Expect(refused).To(Equal(buyers - 5))
			s := summary(ctx)
			Expect(s.UnitsLeft).To(BeZero())
			Expect(s.UnitsSold).To(Equal(5))
		})

		It("keeps units on hand equal to the ledger under mixed concurrent traffic", func(ctx SpecContext) {
			_, err := record(ctx, admin, domain.MovementRestock, 10)
			Expect(err).NotTo(HaveOccurred())

			var wg sync.WaitGroup
			start := make(chan struct{})
			ops := []domain.MovementType{}
			for range 15 {
				ops = append(ops, domain.MovementSale)
			}
			for range 5 {
				ops = append(ops, domain.MovementRestock)
			}
			for range 5 {
				ops = append(ops, domain.MovementReturn)
			}
			for _, op := range ops {
				wg.Add(1)
				go func() {
					defer GinkgoRecover()
					defer wg.Done()
					<-start
					// Conflicts (oversell, return > sold) are expected; anything else is a bug.
					_, err := record(ctx, admin, op, 2)
					if err != nil {
						Expect(err).To(MatchError(domain.ErrConflict))
					}
				}()
			}
			close(start)
			wg.Wait()

			var onHand, ledger int
			Expect(pool.QueryRow(ctx, `SELECT quantity_on_hand FROM product_variants WHERE id = $1`, variant.ID).Scan(&onHand)).To(Succeed())
			Expect(pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity),0) FROM stock_movements WHERE variant_id = $1`, variant.ID).Scan(&ledger)).To(Succeed())
			Expect(onHand).To(Equal(ledger))
			Expect(onHand).To(BeNumerically(">=", 0))
		})
	})
})
