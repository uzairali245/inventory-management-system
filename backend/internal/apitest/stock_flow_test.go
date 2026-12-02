package apitest_test

import (
	"net/http"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Mirrors the manual verification flow in PLAN.md §10.
var _ = Describe("Stock flow (end to end)", Ordered, Label("integration"), func() {
	var (
		admin, staff string
		barcode      string
		variantID    string
		productID    string
	)
	c := newClient()

	BeforeAll(func(ctx SpecContext) {
		Expect(tdb.Truncate(ctx)).To(Succeed())
		Expect(tdb.Seed(ctx)).To(Succeed())
		admin = login(newClient(), "admin@example.com", "Admin123!")
		staff = login(newClient(), "staff@example.com", "Staff123!")
	})

	It("creates a product with 3 colours and restocks 20", func() {
		p := call(c, "POST", "/api/v1/products", admin, map[string]any{
			"name": "Jersey Everyday Plus", "material": "jersey", "style": "rectangle", "base_price": "10.00",
		})
		Expect(p.Status).To(Equal(http.StatusCreated))
		productID = data(p)["id"].(string)

		for i, colour := range []map[string]any{
			{"colour_name": "Black", "colour_hex": "#000000", "sku": "JEP-BLK"},
			{"colour_name": "Ivory", "colour_hex": "#FFFFF0", "sku": "JEP-IVR"},
			{"colour_name": "Olive", "colour_hex": "#808000", "sku": "JEP-OLV"},
		} {
			v := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, colour)
			Expect(v.Status).To(Equal(http.StatusCreated))
			if i == 0 {
				variantID = data(v)["id"].(string)
				barcode = data(v)["barcode"].(string)
			}
		}

		r := call(c, "POST", "/api/v1/movements", staff, map[string]any{
			"variant_id": variantID, "type": "restock", "quantity": 20, "note": "Opening stock",
		})
		Expect(r.Status).To(Equal(http.StatusCreated), "%v", r.Body)
		Expect(data(r)["quantity"]).To(BeNumerically("==", 20))
		Expect(data(r)["variant"]).To(HaveKeyWithValue("units_left", BeNumerically("==", 20)))
	})

	It("finds the colour by barcode, sells 3 by scanning, and reports 20 / 3 / 17", func() {
		scan := call(c, "GET", "/api/v1/variants?barcode="+barcode, staff, nil)
		Expect(scan.Body["data"]).To(HaveLen(1))

		sale := call(c, "POST", "/api/v1/movements", staff, map[string]any{
			"barcode": barcode, "type": "sale", "quantity": 3,
		})
		Expect(sale.Status).To(Equal(http.StatusCreated), "%v", sale.Body)
		Expect(data(sale)["quantity"]).To(BeNumerically("==", -3))
		Expect(data(sale)["unit_price"]).To(Equal("10.00"))
		Expect(data(sale)["variant"]).To(HaveKeyWithValue("units_left", BeNumerically("==", 17)))

		v := call(c, "GET", "/api/v1/variants/"+variantID, staff, nil)
		Expect(data(v)["units_received"]).To(BeNumerically("==", 20))
		Expect(data(v)["units_sold"]).To(BeNumerically("==", 3))
		Expect(data(v)["units_left"]).To(BeNumerically("==", 17))
		Expect(data(v)["revenue"]).To(Equal("30.00"))
	})

	It("returns 409 when selling more than is on hand, and 405 for a wrong method", func() {
		over := call(c, "POST", "/api/v1/movements", staff, map[string]any{
			"barcode": barcode, "type": "sale", "quantity": 18,
		})
		Expect(over.Status).To(Equal(http.StatusConflict))
		Expect(over.Body["error"]).To(HaveKeyWithValue("code", "insufficient_stock"))
		Expect(over.Body["error"]).To(HaveKeyWithValue("details", map[string]any{"available": 17.0, "requested": 18.0}))

		Expect(call(c, "PUT", "/api/v1/movements", staff, map[string]any{}).Status).To(Equal(http.StatusMethodNotAllowed))
	})

	It("lets staff sell, return and restock, but not adjust or write off", func() {
		Expect(call(c, "POST", "/api/v1/movements", staff, map[string]any{
			"variant_id": variantID, "type": "return", "quantity": 1, "note": "Wrong colour",
		}).Status).To(Equal(http.StatusCreated))

		for _, t := range []string{"adjustment", "damaged"} {
			r := call(c, "POST", "/api/v1/movements", staff, map[string]any{"variant_id": variantID, "type": t, "quantity": 1})
			Expect(r.Status).To(Equal(http.StatusForbidden), t)
		}
		adj := call(c, "POST", "/api/v1/movements", admin, map[string]any{
			"variant_id": variantID, "type": "adjustment", "quantity": -2, "note": "Stock count",
		})
		Expect(adj.Status).To(Equal(http.StatusCreated))
		Expect(data(adj)["variant"]).To(HaveKeyWithValue("units_left", BeNumerically("==", 16)))
	})

	It("never oversells under a burst of simultaneous scans", func() {
		var (
			wg    sync.WaitGroup
			start = make(chan struct{})
			mu    sync.Mutex
			codes = map[int]int{}
		)
		for range 30 { // 16 on hand, 30 shoppers
			wg.Add(1)
			go func() {
				defer GinkgoRecover()
				defer wg.Done()
				<-start
				r := call(newClient(), "POST", "/api/v1/movements", staff, map[string]any{
					"barcode": barcode, "type": "sale", "quantity": 1,
				})
				mu.Lock()
				codes[r.Status]++
				mu.Unlock()
			}()
		}
		close(start)
		wg.Wait()

		Expect(codes).To(Equal(map[int]int{http.StatusCreated: 16, http.StatusConflict: 14}))
		v := call(c, "GET", "/api/v1/variants/"+variantID, staff, nil)
		Expect(data(v)["units_left"]).To(BeNumerically("==", 0))
	})

	It("shows the history, newest first, filterable by type and product", func() {
		hist := call(c, "GET", "/api/v1/variants/"+variantID+"/movements?limit=100", staff, nil)
		Expect(hist.Status).To(Equal(http.StatusOK))
		rows := hist.Body["data"].([]any)
		Expect(rows).To(HaveLen(1 + 1 + 1 + 1 + 16)) // restock, sale(3), return, adjustment, 16 scan sales
		Expect(rows[len(rows)-1].(map[string]any)["type"]).To(Equal("restock"))
		Expect(rows[len(rows)-1].(map[string]any)["user_name"]).To(Equal("Demo Staff"))

		returns := call(c, "GET", "/api/v1/movements?type=return&product_id="+productID, staff, nil)
		Expect(returns.Body["meta"]).To(HaveKeyWithValue("total", BeNumerically("==", 1)))
		id := returns.Body["data"].([]any)[0].(map[string]any)["id"].(string)

		one := call(c, "GET", "/api/v1/movements/"+id, staff, nil)
		Expect(one.Status).To(Equal(http.StatusOK))
		Expect(data(one)["note"]).To(Equal("Wrong colour"))

		// The ledger cannot be edited or deleted.
		Expect(call(c, "DELETE", "/api/v1/movements/"+id, admin, nil).Status).To(Equal(http.StatusMethodNotAllowed))
	})
})
