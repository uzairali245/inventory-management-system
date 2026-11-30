package handler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/router"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

var _ = Describe("Health endpoints", func() {
	var (
		pinger fakePinger
		srv    http.Handler
	)

	JustBeforeEach(func() {
		srv = router.New(router.Deps{
			Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
			CORSOrigins: []string{"http://localhost:3000"},
			Health:      handler.NewHealthHandler(pinger),
		})
	})

	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	Describe("GET /healthz", func() {
		It("returns 200 with status ok", func() {
			rec := do(http.MethodGet, "/healthz")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(`{"status":"ok"}`))
		})

		It("sets a request id header", func() {
			rec := do(http.MethodGet, "/healthz")
			Expect(rec.Header().Get("X-Request-ID")).NotTo(BeEmpty())
		})

		It("returns 405 with an Allow header for the wrong method", func() {
			rec := do(http.MethodPost, "/healthz")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusMethodNotAllowed))
			Expect(rec.Header().Get("Allow")).To(ContainSubstring("GET"))
			Expect(rec.Body.String()).To(ContainSubstring(`"method_not_allowed"`))
		})
	})

	Describe("GET /readyz", func() {
		Context("when the database is reachable", func() {
			BeforeEach(func() { pinger = fakePinger{} })

			It("returns 200", func() {
				rec := do(http.MethodGet, "/readyz")
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
				Expect(rec.Body.String()).To(MatchJSON(`{"status":"ready"}`))
			})
		})

		Context("when the database is down", func() {
			BeforeEach(func() { pinger = fakePinger{err: errors.New("boom")} })

			It("returns 503 with the error envelope", func() {
				rec := do(http.MethodGet, "/readyz")
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusServiceUnavailable))
				Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"not_ready","message":"database unavailable"}}`))
			})
		})
	})

	Describe("unknown routes", func() {
		It("returns 404 with the error envelope", func() {
			rec := do(http.MethodGet, "/nope")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusNotFound))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"not_found","message":"resource not found"}}`))
		})
	})
})
