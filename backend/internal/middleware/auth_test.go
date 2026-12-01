package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/middleware"
)

type fakeVerifier map[string]domain.Principal

func (f fakeVerifier) Verify(tok string) (domain.Principal, error) {
	if p, ok := f[tok]; ok {
		return p, nil
	}
	return domain.Principal{}, errors.New("bad token")
}

var _ = Describe("Auth middleware", func() {
	adminP := domain.Principal{UserID: uuid.New(), Role: domain.RoleAdmin}
	staffP := domain.Principal{UserID: uuid.New(), Role: domain.RoleStaff}
	verifier := fakeVerifier{"admin-token": adminP, "staff-token": staffP}

	var seen *domain.Principal
	final := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.PrincipalFrom(r.Context())
		seen = &p
		w.WriteHeader(http.StatusOK)
	})
	BeforeEach(func() { seen = nil })

	serve := func(h http.Handler, authz string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	Describe("Authenticate", func() {
		h := middleware.Authenticate(verifier)(final)

		It("puts the principal in the context for a valid token", func() {
			rec := serve(h, "Bearer staff-token")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(*seen).To(Equal(staffP))
		})

		It("accepts a case-insensitive scheme", func() {
			Expect(serve(h, "bearer admin-token").Result()).To(HaveHTTPStatus(http.StatusOK))
		})

		DescribeTable("returns 401 with WWW-Authenticate",
			func(authz string) {
				rec := serve(h, authz)
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
				Expect(rec.Header().Get("WWW-Authenticate")).To(HavePrefix("Bearer"))
				Expect(rec.Body.String()).To(ContainSubstring(`"unauthenticated"`))
				Expect(seen).To(BeNil())
			},
			Entry("no header", ""),
			Entry("wrong scheme", "Basic dXNlcjpwYXNz"),
			Entry("empty token", "Bearer "),
			Entry("invalid / expired / tampered token", "Bearer forged"),
		)
	})

	Describe("RequireRole", func() {
		adminOnly := httpx.Chain(final, middleware.Authenticate(verifier), middleware.RequireRole(domain.RoleAdmin))

		It("lets admins through", func() {
			Expect(serve(adminOnly, "Bearer admin-token").Result()).To(HaveHTTPStatus(http.StatusOK))
		})

		It("returns 403 for staff", func() {
			rec := serve(adminOnly, "Bearer staff-token")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusForbidden))
			Expect(rec.Body.String()).To(ContainSubstring(`"forbidden"`))
			Expect(seen).To(BeNil())
		})

		It("returns 401 when used without Authenticate", func() {
			rec := serve(middleware.RequireRole(domain.RoleAdmin)(final), "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
		})
	})
})
