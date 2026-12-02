package apitest_test

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Reports (end to end, seeded data)", Ordered, Label("integration"), func() {
	var admin, staff string
	c := newClient()

	BeforeAll(func(ctx SpecContext) {
		Expect(tdb.Truncate(ctx)).To(Succeed())
		Expect(tdb.Seed(ctx)).To(Succeed())
		admin = login(newClient(), "admin@example.com", "Admin123!")
		staff = login(newClient(), "staff@example.com", "Staff123!")
	})

	It("keeps the summary consistent with the low-stock report", func() {
		sum := call(c, "GET", "/api/v1/reports/summary", staff, nil)
		Expect(sum.Status).To(Equal(http.StatusOK))
		Expect(data(sum)["sku_count"]).To(BeNumerically("==", 34))
		Expect(data(sum)).NotTo(HaveKey("stock_value"))
		Expect(data(sum)["units_sold_7d"]).To(BeNumerically(">", 0))

		low := call(c, "GET", "/api/v1/reports/low-stock", staff, nil)
		Expect(low.Status).To(Equal(http.StatusOK))
		Expect(low.Body["data"]).To(HaveLen(int(data(sum)["low_stock_count"].(float64))))
		for _, raw := range low.Body["data"].([]any) {
			it := raw.(map[string]any)
			Expect(it["units_left"]).To(BeNumerically("<=", it["reorder_level"]))
			Expect(it["suggested_order_qty"]).To(BeNumerically(">=", 1))
		}

		Expect(data(call(c, "GET", "/api/v1/reports/summary", admin, nil))).To(HaveKey("stock_value"))
	})

	It("agrees with each product's own figures in the top-sellers report", func() {
		top := call(c, "GET", "/api/v1/reports/top-sellers?period=365d&group_by=product&limit=50", staff, nil)
		Expect(top.Status).To(Equal(http.StatusOK))
		rows := top.Body["data"].([]any)
		Expect(rows).To(HaveLen(6)) // the seed's whole history is ~6 weeks

		for i, raw := range rows {
			row := raw.(map[string]any)
			Expect(row["rank"]).To(BeNumerically("==", i+1))
			detail := data(call(c, "GET", "/api/v1/products/"+row["product_id"].(string), staff, nil))
			sold := 0.0
			for _, v := range detail["variants"].([]any) {
				sold += v.(map[string]any)["units_sold"].(float64)
			}
			Expect(row["units_sold"]).To(BeNumerically("==", sold), row["product_name"])
		}
	})

	It("returns one row per day for the sales chart", func() {
		days := call(c, "GET", "/api/v1/reports/sales-by-day?period=30d", staff, nil)
		Expect(days.Status).To(Equal(http.StatusOK))
		Expect(days.Body["data"]).To(HaveLen(30))
		first := days.Body["data"].([]any)[0].(map[string]any)
		Expect(first["day"]).To(MatchRegexp(`^\d{4}-\d{2}-\d{2}$`))
	})

	It("moves the numbers when a sale is recorded", func() {
		before := data(call(c, "GET", "/api/v1/reports/summary", staff, nil))["units_sold_7d"].(float64)
		r := call(c, "POST", "/api/v1/movements", staff, map[string]any{"barcode": "5012345000022", "type": "sale", "quantity": 2})
		Expect(r.Status).To(Equal(http.StatusCreated))
		after := data(call(c, "GET", "/api/v1/reports/summary", staff, nil))["units_sold_7d"].(float64)
		Expect(after - before).To(Equal(2.0))

		days := call(c, "GET", "/api/v1/reports/sales-by-day?period=7d", staff, nil).Body["data"].([]any)
		Expect(days[len(days)-1].(map[string]any)["units_sold"]).To(BeNumerically(">=", 2))
	})
})
