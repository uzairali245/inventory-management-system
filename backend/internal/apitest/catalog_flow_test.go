package apitest_test

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Catalogue flow (end to end)", Ordered, Label("integration"), func() {
	var admin, staff string
	c := newClient()

	BeforeAll(func(ctx SpecContext) {
		Expect(tdb.Truncate(ctx)).To(Succeed())
		Expect(tdb.Seed(ctx)).To(Succeed())
		admin = login(newClient(), "admin@example.com", "Admin123!")
		staff = login(newClient(), "staff@example.com", "Staff123!")
	})

	It("creates a hijab with colours, finds it, scans it, and archives it", func() {
		cats := call(c, "GET", "/api/v1/categories", staff, nil)
		Expect(cats.Status).To(Equal(http.StatusOK))
		var occasionID string
		for _, raw := range cats.Body["data"].([]any) {
			if cat := raw.(map[string]any); cat["name"] == "Occasion" {
				occasionID = cat["id"].(string)
			}
		}
		Expect(occasionID).NotTo(BeEmpty())

		// Admin creates a design...
		created := call(c, "POST", "/api/v1/products", admin, map[string]any{
			"name": "Crinkle Crepe Khimar", "material": "crepe", "style": "khimar",
			"category_id": occasionID, "base_price": "19.99", "cost_price": "7.25", "length_cm": 120,
		})
		Expect(created.Status).To(Equal(http.StatusCreated), "%v", created.Body)
		productID := data(created)["id"].(string)

		// ...and three colours: one with a supplied EAN-13, one generated, one with a price override.
		v1 := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Sand", "colour_hex": "#c2b280", "sku": "crp-kh-sand", "barcode": "4006381333931",
		})
		Expect(v1.Status).To(Equal(http.StatusCreated), "%v", v1.Body)
		Expect(data(v1)["sku"]).To(Equal("CRP-KH-SAND"))
		Expect(data(v1)["colour_hex"]).To(Equal("#C2B280"))
		Expect(data(v1)["units_left"]).To(BeNumerically("==", 0))

		v2 := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Plum", "colour_hex": "#673147", "sku": "CRP-KH-PLUM",
		})
		Expect(v2.Status).To(Equal(http.StatusCreated))
		generated := data(v2)["barcode"].(string)
		Expect(generated).To(MatchRegexp(`^200\d{10}$`))

		v3 := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Gold", "colour_hex": "#D4AF37", "sku": "CRP-KH-GOLD", "price_override": "24.99",
		})
		Expect(v3.Status).To(Equal(http.StatusCreated))
		Expect(data(v3)["unit_price"]).To(Equal("24.99"))

		// Duplicates and bad barcodes are rejected.
		dup := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Sand 2", "colour_hex": "#c2b280", "sku": "CRP-KH-SAND", "barcode": "4006381333931",
		})
		Expect(dup.Status).To(Equal(http.StatusConflict))
		badEAN := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Teal", "colour_hex": "#008080", "sku": "CRP-KH-TEAL", "barcode": "4006381333932",
		})
		Expect(badEAN.Status).To(Equal(http.StatusUnprocessableEntity))

		// Staff search finds it (typo-tolerant), with swatches, and without cost price.
		list := call(c, "GET", "/api/v1/products?search=crinkle%20crep&material=crepe", staff, nil)
		Expect(list.Status).To(Equal(http.StatusOK))
		Expect(list.Body["data"]).To(HaveLen(1))
		row := list.Body["data"].([]any)[0].(map[string]any)
		Expect(row["colours"]).To(HaveLen(3))
		Expect(row).NotTo(HaveKey("cost_price"))
		Expect(row["category"]).To(HaveKeyWithValue("name", "Occasion"))

		// Barcode scan resolves the generated barcode to the right colour.
		scan := call(c, "GET", "/api/v1/variants?barcode="+generated, staff, nil)
		Expect(scan.Status).To(Equal(http.StatusOK))
		Expect(scan.Body["data"]).To(HaveLen(1))
		hit := scan.Body["data"].([]any)[0].(map[string]any)
		Expect(hit["colour_name"]).To(Equal("Plum"))
		Expect(hit["product_name"]).To(Equal("Crinkle Crepe Khimar"))
		Expect(hit["unit_price"]).To(Equal("19.99"))

		miss := call(c, "GET", "/api/v1/variants?barcode=0000000000000", staff, nil)
		Expect(miss.Body["data"]).To(BeEmpty())

		// Detail shows every colour's stock figures.
		detail := call(c, "GET", "/api/v1/products/"+productID, admin, nil)
		Expect(detail.Status).To(Equal(http.StatusOK))
		Expect(data(detail)["variants"]).To(HaveLen(3))
		Expect(data(detail)["cost_price"]).To(Equal("7.25"))

		// Archive: gone from the default list, visible with status=archived, restorable.
		Expect(call(c, "DELETE", "/api/v1/products/"+productID, admin, nil).Status).To(Equal(http.StatusNoContent))
		Expect(call(c, "GET", "/api/v1/products?search=crinkle", staff, nil).Body["data"]).To(BeEmpty())
		Expect(call(c, "GET", "/api/v1/products?search=crinkle&status=archived", staff, nil).Body["data"]).To(HaveLen(1))
		noColours := call(c, "POST", "/api/v1/products/"+productID+"/variants", admin, map[string]any{
			"colour_name": "Teal", "colour_hex": "#008080", "sku": "CRP-KH-TEAL",
		})
		Expect(noColours.Status).To(Equal(http.StatusConflict))

		restored := call(c, "PATCH", "/api/v1/products/"+productID, admin, map[string]any{"is_active": true, "category_id": nil})
		Expect(restored.Status).To(Equal(http.StatusOK))
		Expect(data(restored)["is_active"]).To(BeTrue())
		Expect(data(restored)["category"]).To(BeNil())

		// A colour with no history can be deleted.
		Expect(call(c, "DELETE", "/api/v1/variants/"+data(v3)["id"].(string), admin, nil).Status).To(Equal(http.StatusNoContent))
	})

	It("refuses to delete a seeded colour that has stock history", func() {
		scan := call(c, "GET", "/api/v1/variants?sku=chf-sq-drose", staff, nil)
		Expect(scan.Body["data"]).To(HaveLen(1))
		id := scan.Body["data"].([]any)[0].(map[string]any)["id"].(string)
		del := call(c, "DELETE", "/api/v1/variants/"+id, admin, nil)
		Expect(del.Status).To(Equal(http.StatusConflict))
		Expect(del.Body["error"]).To(HaveKeyWithValue("code", "variant_has_history"))
	})

	It("filters low-stock products and sorts by price", func() {
		low := call(c, "GET", "/api/v1/products?low_stock=true", staff, nil)
		Expect(low.Status).To(Equal(http.StatusOK))
		for _, raw := range low.Body["data"].([]any) {
			Expect(raw.(map[string]any)["has_low_stock"]).To(BeTrue())
		}
		byPrice := call(c, "GET", "/api/v1/products?sort=-base_price&limit=1", staff, nil)
		Expect(byPrice.Body["data"].([]any)[0].(map[string]any)["name"]).To(Equal("Satin Occasion Wrap"))
	})
})
