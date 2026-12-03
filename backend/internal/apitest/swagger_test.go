package apitest_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/testdb"
)

type swaggerSpec struct {
	BasePath string                                `json:"basePath"`
	Paths    map[string]map[string]json.RawMessage `json:"paths"`
}

var _ = Describe("Swagger docs", Ordered, Label("integration"), func() {
	var spec swaggerSpec

	BeforeAll(func() {
		raw, err := os.ReadFile(filepath.Join(testdb.BackendDir(), "docs", "swagger.json"))
		Expect(err).NotTo(HaveOccurred())
		Expect(json.Unmarshal(raw, &spec)).To(Succeed())
	})

	It("serves the UI and the spec", func() {
		res, err := http.Get(server.URL + "/swagger/index.html")
		Expect(err).NotTo(HaveOccurred())
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		Expect(res.StatusCode).To(Equal(http.StatusOK))
		Expect(string(body)).To(ContainSubstring("swagger-ui"))

		res, err = http.Get(server.URL + "/swagger/doc.json")
		Expect(err).NotTo(HaveOccurred())
		body, _ = io.ReadAll(res.Body)
		_ = res.Body.Close()
		Expect(res.StatusCode).To(Equal(http.StatusOK))
		var served swaggerSpec
		Expect(json.Unmarshal(body, &served)).To(Succeed())
		Expect(served.Paths).To(HaveLen(len(spec.Paths)))
	})

	It("documents only routes the server really has, with the right auth", func() {
		public := map[string]bool{
			"POST /sessions": true, "POST /sessions/refresh": true, "DELETE /sessions/current": true,
		}
		ops := 0
		for path, methods := range spec.Paths {
			for method := range methods {
				ops++
				m := strings.ToUpper(method)
				url := server.URL + spec.BasePath + strings.ReplaceAll(path, "{id}", uuid.NewString())
				req, _ := http.NewRequest(m, url, strings.NewReader("{}"))
				res, err := http.DefaultClient.Do(req)
				Expect(err).NotTo(HaveOccurred())
				_ = res.Body.Close()

				label := m + " " + path
				Expect(res.StatusCode).NotTo(BeElementOf(http.StatusNotFound, http.StatusMethodNotAllowed),
					"%s is documented but not routed", label)
				if !public[label] {
					Expect(res.StatusCode).To(Equal(http.StatusUnauthorized), "%s should require a token", label)
				}
			}
		}
		Expect(ops).To(Equal(32))
	})
})
