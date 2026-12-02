package domain_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

var _ = Describe("EAN-13", func() {
	DescribeTable("ValidEAN13",
		func(code string, valid bool) { Expect(domain.ValidEAN13(code)).To(Equal(valid)) },
		Entry("valid (seed data)", "5012345000015", true),
		Entry("valid (real-world)", "4006381333931", true),
		Entry("wrong check digit", "5012345000016", false),
		Entry("too short", "501234500001", false),
		Entry("letters", "50123450000AB", false),
	)

	It("generates valid, unique in-store codes in the 200 range", func() {
		seen := map[string]bool{}
		for range 200 {
			c, err := domain.NewInStoreEAN13()
			Expect(err).NotTo(HaveOccurred())
			Expect(c).To(HavePrefix("200"))
			Expect(domain.ValidEAN13(c)).To(BeTrue(), c)
			seen[c] = true
		}
		Expect(len(seen)).To(BeNumerically(">", 195))
	})
})
