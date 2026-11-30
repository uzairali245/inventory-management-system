package middleware_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/middleware"
)

var _ = Describe("Middleware", func() {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	Describe("RequestID", func() {
		It("reuses an incoming request id", func() {
			var seen string
			h := middleware.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = middleware.GetRequestID(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-Request-ID", "abc-123")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			Expect(seen).To(Equal("abc-123"))
			Expect(rec.Header().Get("X-Request-ID")).To(Equal("abc-123"))
		})
	})

	Describe("Recoverer", func() {
		It("converts a panic into a 500 JSON error", func() {
			h := middleware.Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				panic("kaboom")
			}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusInternalServerError))
			Expect(rec.Body.String()).To(ContainSubstring(`"internal_error"`))
		})
	})

	Describe("CORS", func() {
		h := middleware.CORS([]string{"http://localhost:3000"})(ok)

		DescribeTable("origin handling",
			func(origin, wantAllow string) {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Origin", origin)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				Expect(rec.Header().Get("Access-Control-Allow-Origin")).To(Equal(wantAllow))
			},
			Entry("allowed origin", "http://localhost:3000", "http://localhost:3000"),
			Entry("disallowed origin", "http://evil.example", ""),
		)

		It("answers preflight requests with 204", func() {
			req := httptest.NewRequest(http.MethodOptions, "/api/v1/products", nil)
			req.Header.Set("Origin", "http://localhost:3000")
			req.Header.Set("Access-Control-Request-Method", "POST")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusNoContent))
			Expect(rec.Header().Get("Access-Control-Allow-Methods")).To(ContainSubstring("POST"))
		})
	})
})
