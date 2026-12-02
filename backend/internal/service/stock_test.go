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
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/service/mocks"
)

var _ = Describe("StockService", func() {
	var (
		ctrl    *gomock.Controller
		repo    *mocks.MockStockRepository
		tx      *mocks.MockStockTx
		svc     *service.StockService
		ctx     context.Context
		admin   domain.Principal
		staff   domain.Principal
		variant domain.Variant
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		repo = mocks.NewMockStockRepository(ctrl)
		tx = mocks.NewMockStockTx(ctrl)
		svc = service.NewStockService(repo)
		ctx = context.Background()
		admin = domain.Principal{UserID: uuid.New(), Role: domain.RoleAdmin}
		staff = domain.Principal{UserID: uuid.New(), Role: domain.RoleStaff}
		variant = domain.Variant{
			ID: uuid.New(), ProductID: uuid.New(), ProductName: "Premium Chiffon Square",
			ColourName: "Dusty Rose", SKU: "CHF-SQ-DROSE", Barcode: "5012345000015",
			QuantityOnHand: 5, ReorderLevel: 3, UnitPrice: decimal.RequireFromString("12.99"),
		}
	})

	// lockReturns makes InVariantTx run the service's callback against the
	// mock transaction with the given locked variant.
	lockReturns := func(v domain.Variant) {
		repo.EXPECT().InVariantTx(ctx, gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, _ domain.VariantRef, fn func(context.Context, repository.StockTx, domain.Variant) error) error {
				return fn(ctx, tx, v)
			})
	}
	// expectWrite expects the ledger insert and the stock update for delta.
	expectWrite := func(delta int, check func(domain.Movement)) {
		tx.EXPECT().InsertMovement(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, m domain.Movement) (domain.Movement, error) {
			Expect(m.Quantity).To(Equal(delta))
			if check != nil {
				check(m)
			}
			m.ID = uuid.New()
			return m, nil
		})
		tx.EXPECT().ApplyDelta(ctx, variant.ID, delta).Return(variant.QuantityOnHand+delta, nil)
	}
	ref := func() domain.VariantRef { return domain.VariantRef{ID: &variant.ID} }

	Describe("sales", func() {
		It("records a negative movement at the colour's price and returns the new stock level", func() {
			lockReturns(variant)
			expectWrite(-2, func(m domain.Movement) {
				Expect(m.Type).To(Equal(domain.MovementSale))
				Expect(m.UnitPrice.String()).To(Equal("12.99"))
				Expect(*m.UserID).To(Equal(staff.UserID))
			})
			res, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementSale, Quantity: 2})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Variant.QuantityOnHand).To(Equal(3))
			Expect(res.Variant.IsLowStock()).To(BeTrue()) // 3 <= reorder level 3
			Expect(res.Movement.ProductName).To(Equal("Premium Chiffon Square"))
		})

		It("honours an explicit (e.g. discounted) price", func() {
			lockReturns(variant)
			expectWrite(-1, func(m domain.Movement) { Expect(m.UnitPrice.String()).To(Equal("9.99")) })
			p := decimal.RequireFromString("9.99")
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementSale, Quantity: 1, UnitPrice: &p})
			Expect(err).NotTo(HaveOccurred())
		})

		It("can sell the last unit", func() {
			lockReturns(variant)
			expectWrite(-5, nil)
			res, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementSale, Quantity: 5})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Variant.QuantityOnHand).To(BeZero())
		})

		It("refuses to oversell, reporting available and requested, without writing", func() {
			lockReturns(variant)
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementSale, Quantity: 6})
			var serr *domain.InsufficientStockError
			Expect(errors.As(err, &serr)).To(BeTrue())
			Expect(*serr).To(Equal(domain.InsufficientStockError{Available: 5, Requested: 6}))
			Expect(err).To(MatchError(domain.ErrConflict))
		})
	})

	Describe("returns", func() {
		It("adds stock back when no more than the net units sold are returned", func() {
			lockReturns(variant)
			tx.EXPECT().NetUnitsSold(ctx, variant.ID).Return(4, nil)
			expectWrite(+2, func(m domain.Movement) { Expect(m.UnitPrice).NotTo(BeNil()) })
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementReturn, Quantity: 2})
			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses to return more than was sold", func() {
			lockReturns(variant)
			tx.EXPECT().NetUnitsSold(ctx, variant.ID).Return(1, nil)
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementReturn, Quantity: 2})
			Expect(err).To(MatchError(domain.ErrConflict))
			Expect(err.(*domain.ConflictError).Code).To(Equal("return_exceeds_sales"))
		})
	})

	Describe("restocks", func() {
		It("records a positive movement without a price", func() {
			lockReturns(variant)
			expectWrite(+20, func(m domain.Movement) {
				Expect(m.UnitPrice).To(BeNil())
				Expect(m.Note).To(Equal("Supplier delivery"))
			})
			res, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{
				Ref: ref(), Type: domain.MovementRestock, Quantity: 20, Note: "  Supplier delivery ",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Variant.QuantityOnHand).To(Equal(25))
		})

		It("rejects a unit price on non-sale types", func() {
			p := decimal.RequireFromString("3.00")
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementRestock, Quantity: 1, UnitPrice: &p})
			var verr *domain.ValidationError
			Expect(errors.As(err, &verr)).To(BeTrue())
			Expect(verr.Fields).To(HaveKey("unit_price"))
		})
	})

	Describe("admin-only movements", func() {
		DescribeTable("are forbidden for staff",
			func(t domain.MovementType) {
				_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: t, Quantity: 1})
				Expect(err).To(MatchError(domain.ErrForbidden))
			},
			Entry("adjustment", domain.MovementAdjustment),
			Entry("damaged", domain.MovementDamaged),
		)

		It("applies a signed adjustment as given", func() {
			lockReturns(variant)
			expectWrite(-2, nil)
			res, err := svc.RecordMovement(ctx, admin, service.RecordMovementInput{
				Ref: ref(), Type: domain.MovementAdjustment, Quantity: -2, Note: "Stock count",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Variant.QuantityOnHand).To(Equal(3))
		})

		It("does not let an adjustment take stock below zero", func() {
			lockReturns(variant)
			_, err := svc.RecordMovement(ctx, admin, service.RecordMovementInput{Ref: ref(), Type: domain.MovementAdjustment, Quantity: -9})
			Expect(err).To(MatchError(domain.ErrConflict))
		})

		It("records damaged stock as a removal", func() {
			lockReturns(variant)
			expectWrite(-1, nil)
			_, err := svc.RecordMovement(ctx, admin, service.RecordMovementInput{Ref: ref(), Type: domain.MovementDamaged, Quantity: 1})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("unknown colours", func() {
		It("reports an unknown barcode against the barcode field", func() {
			bc := "0000000000000"
			repo.EXPECT().InVariantTx(ctx, domain.VariantRef{Barcode: &bc}, gomock.Any()).Return(domain.ErrNotFound)
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{
				Ref: domain.VariantRef{Barcode: &bc}, Type: domain.MovementSale, Quantity: 1,
			})
			var verr *domain.ValidationError
			Expect(errors.As(err, &verr)).To(BeTrue())
			Expect(verr.Fields).To(HaveKeyWithValue("barcode", "no colour has this barcode"))
		})

		It("reports an unknown variant_id against that field", func() {
			repo.EXPECT().InVariantTx(ctx, gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)
			_, err := svc.RecordMovement(ctx, staff, service.RecordMovementInput{Ref: ref(), Type: domain.MovementSale, Quantity: 1})
			var verr *domain.ValidationError
			Expect(errors.As(err, &verr)).To(BeTrue())
			Expect(verr.Fields).To(HaveKey("variant_id"))
		})
	})

	Describe("VariantMovements", func() {
		It("returns 404 for an unknown colour", func() {
			repo.EXPECT().VariantExists(ctx, variant.ID).Return(false, nil)
			_, _, err := svc.VariantMovements(ctx, variant.ID, domain.Page{Page: 1, Limit: 20})
			Expect(err).To(MatchError(domain.ErrNotFound))
		})

		It("filters the ledger by colour", func() {
			repo.EXPECT().VariantExists(ctx, variant.ID).Return(true, nil)
			repo.EXPECT().ListMovements(ctx, domain.MovementFilter{VariantID: &variant.ID}, gomock.Any()).Return(nil, 0, nil)
			_, _, err := svc.VariantMovements(ctx, variant.ID, domain.Page{Page: 1, Limit: 20})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
