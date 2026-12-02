package domain_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

var _ = Describe("ParsePeriod", func() {
	DescribeTable("accepts the supported windows",
		func(s string, days int) {
			p, err := domain.ParsePeriod(s)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.Days).To(Equal(days))
			Expect(p.String()).To(Equal(s))
		},
		Entry(nil, "7d", 7), Entry(nil, "30d", 30), Entry(nil, "90d", 90), Entry(nil, "365d", 365),
	)

	It("rejects anything else", func() {
		for _, s := range []string{"", "1d", "30", "week", "-7d"} {
			_, err := domain.ParsePeriod(s)
			Expect(err).To(MatchError("must be one of: 7d, 30d, 90d, 365d"), s)
		}
	})
})
