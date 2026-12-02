package service_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/service/mocks"
)

var _ = Describe("ReportService", func() {
	var (
		ctrl *gomock.Controller
		repo *mocks.MockReportRepository
		svc  *service.ReportService
		ctx  context.Context
		now  time.Time
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		repo = mocks.NewMockReportRepository(ctrl)
		now = time.Date(2026, 12, 3, 15, 45, 0, 0, time.UTC)
		svc = service.NewReportService(repo).WithClock(func() time.Time { return now })
		ctx = context.Background()
	})

	Describe("LowStock reorder advice", func() {
		DescribeTable("derives demand, cover and a suggested order",
			func(left, level, sold30 int, wantAvg float64, wantCover *int, wantOrder int) {
				repo.EXPECT().LowStock(ctx).Return([]domain.LowStockItem{
					{UnitsLeft: left, ReorderLevel: level, UnitsSold30d: sold30},
				}, nil)
				items, err := svc.LowStock(ctx)
				Expect(err).NotTo(HaveOccurred())
				it := items[0]
				Expect(it.AvgDailySales).To(Equal(wantAvg))
				Expect(it.DaysOfCover).To(Equal(wantCover))
				Expect(it.SuggestedOrderQty).To(Equal(wantOrder))
			},
			// 60 sold in 30 days = 2/day; 4 left = 2 days; order 60 + 5 - 4 = 61
			Entry("fast seller", 4, 5, 60, 2.0, ptr(2), 61),
			// 10 sold = 0.33/day; 1 left = 3 days; order ceil(10) + 3 - 1 = 12
			Entry("slow seller", 1, 3, 10, 0.33, ptr(3), 12),
			// sold out: 0 days of cover
			Entry("sold out", 0, 5, 15, 0.5, ptr(0), 20),
			// nothing sold: no rate, so no cover estimate; refill to the reorder level
			Entry("no recent sales", 2, 5, 0, 0.0, nil, 3),
			// at the threshold with no sales: still suggest at least 1
			Entry("minimum order of one", 5, 5, 0, 0.0, nil, 1),
			// more returns than sales: treated as no demand
			Entry("net returns", 3, 5, -2, 0.0, nil, 2),
		)
	})

	Describe("TopSellers", func() {
		It("looks back the whole period and groups by product by default", func() {
			repo.EXPECT().TopProducts(ctx, now.AddDate(0, 0, -30), 10).Return(nil, nil)
			_, err := svc.TopSellers(ctx, domain.Period{Days: 30}, domain.GroupByProduct, 10)
			Expect(err).NotTo(HaveOccurred())
		})

		It("groups by colour when asked", func() {
			repo.EXPECT().TopColours(ctx, now.AddDate(0, 0, -7), 5).Return(nil, nil)
			_, err := svc.TopSellers(ctx, domain.Period{Days: 7}, domain.GroupByColour, 5)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("DailySales", func() {
		It("covers today and the previous N-1 UTC days", func() {
			repo.EXPECT().DailySales(ctx, time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)).Return(nil, nil)
			_, err := svc.DailySales(ctx, domain.Period{Days: 7})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
