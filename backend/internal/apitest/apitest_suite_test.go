// Package apitest runs end-to-end HTTP specs against the fully wired API
// (real router, services, repositories and Postgres).
package apitest_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	_ "github.com/uzairali245/inventory-management-system/backend/docs" // register the OpenAPI spec
	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/router"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/testdb"
)

func TestAPI(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "API Suite")
}

var (
	tdb    *testdb.DB
	server *httptest.Server
)

var _ = BeforeSuite(func(ctx SpecContext) {
	var err error
	tdb, err = testdb.Start(ctx)
	Expect(err).NotTo(HaveOccurred())
	Expect(tdb.MigrateUp()).To(Succeed())

	tokens, err := auth.NewTokenManager("api-spec-secret-0123456789abcdefghij", 15*time.Minute)
	Expect(err).NotTo(HaveOccurred())
	users := repository.NewUserRepo(tdb.Pool)
	sessions := repository.NewSessionRepo(tdb.Pool)

	server = httptest.NewServer(router.New(router.Deps{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins: []string{"http://localhost:3000"},
		Tokens:      tokens,
		Swagger:     true,
		Health:      handler.NewHealthHandler(tdb.Pool),
		Auth: handler.NewAuthHandler(service.NewAuthService(users, sessions, tokens, 7*24*time.Hour),
			handler.CookieConfig{Secure: false}), // httptest serves plain http
		Users:   handler.NewUserHandler(service.NewUserService(users, sessions)),
		Catalog: handler.NewCatalogHandler(service.NewCatalogService(repository.NewCatalogRepo(tdb.Pool))),
		Stock:   handler.NewStockHandler(service.NewStockService(repository.NewStockRepo(tdb.Pool))),
		Reports: handler.NewReportHandler(service.NewReportService(repository.NewReportRepo(tdb.Pool))),
	}))
}, NodeTimeout(2*time.Minute))

var _ = AfterSuite(func(ctx SpecContext) {
	if server != nil {
		server.Close()
	}
	if tdb != nil {
		Expect(tdb.Stop(ctx)).To(Succeed())
	}
})

// newClient returns an HTTP client with its own cookie jar, like a browser.
func newClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}
