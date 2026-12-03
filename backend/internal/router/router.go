// Package router builds the stdlib http.ServeMux and registers all routes.
package router

import (
	"log/slog"
	"net/http"

	httpSwagger "github.com/swaggo/http-swagger/v2"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/middleware"
)

// Deps are the dependencies needed to build the router.
type Deps struct {
	Logger      *slog.Logger
	CORSOrigins []string
	Tokens      middleware.TokenVerifier
	Health      *handler.HealthHandler
	Auth        *handler.AuthHandler
	Users       *handler.UserHandler
	Catalog     *handler.CatalogHandler
	Stock       *handler.StockHandler
	Reports     *handler.ReportHandler
	// Swagger serves the generated API docs at /swagger/. The spec itself is
	// registered by importing the docs package (see cmd/api).
	Swagger bool
}

// New returns the fully wired root handler.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()

	authn := middleware.Authenticate(d.Tokens)
	// staff: any logged-in user. admin: admins only.
	staff := func(h http.HandlerFunc) http.Handler {
		return httpx.Chain(h, authn, middleware.RequireRole(domain.RoleAdmin, domain.RoleStaff))
	}
	admin := func(h http.HandlerFunc) http.Handler {
		return httpx.Chain(h, authn, middleware.RequireRole(domain.RoleAdmin))
	}

	// Ops (unversioned)
	mux.HandleFunc("GET /healthz", d.Health.Healthz)
	mux.HandleFunc("GET /readyz", d.Health.Readyz)
	if d.Swagger {
		mux.Handle("GET /swagger/", httpSwagger.Handler(
			httpSwagger.URL("/swagger/doc.json"),
			httpSwagger.PersistAuthorization(true), // keep the token across page reloads
		))
	}

	// Sessions (public: authenticated by credentials or the refresh cookie)
	mux.HandleFunc("POST /api/v1/sessions", d.Auth.Login)
	mux.HandleFunc("POST /api/v1/sessions/refresh", d.Auth.Refresh)
	mux.HandleFunc("DELETE /api/v1/sessions/current", d.Auth.Logout)

	// Users
	mux.Handle("GET /api/v1/users/me", staff(d.Users.Me))
	mux.Handle("GET /api/v1/users", admin(d.Users.List))
	mux.Handle("POST /api/v1/users", admin(d.Users.Create))
	mux.Handle("GET /api/v1/users/{id}", admin(d.Users.Get))
	mux.Handle("PATCH /api/v1/users/{id}", admin(d.Users.Update))
	mux.Handle("DELETE /api/v1/users/{id}", admin(d.Users.Delete))

	// Categories
	mux.Handle("GET /api/v1/categories", staff(d.Catalog.ListCategories))
	mux.Handle("POST /api/v1/categories", admin(d.Catalog.CreateCategory))
	mux.Handle("PATCH /api/v1/categories/{id}", admin(d.Catalog.RenameCategory))
	mux.Handle("DELETE /api/v1/categories/{id}", admin(d.Catalog.DeleteCategory))

	// Products (hijab designs)
	mux.Handle("GET /api/v1/products", staff(d.Catalog.ListProducts))
	mux.Handle("POST /api/v1/products", admin(d.Catalog.CreateProduct))
	mux.Handle("GET /api/v1/products/{id}", staff(d.Catalog.GetProduct))
	mux.Handle("PATCH /api/v1/products/{id}", admin(d.Catalog.UpdateProduct))
	mux.Handle("DELETE /api/v1/products/{id}", admin(d.Catalog.ArchiveProduct))

	// Variants (colours)
	mux.Handle("GET /api/v1/products/{id}/variants", staff(d.Catalog.ListProductVariants))
	mux.Handle("POST /api/v1/products/{id}/variants", admin(d.Catalog.CreateVariant))
	mux.Handle("GET /api/v1/variants", staff(d.Catalog.ListVariants))
	mux.Handle("GET /api/v1/variants/{id}", staff(d.Catalog.GetVariant))
	mux.Handle("PATCH /api/v1/variants/{id}", admin(d.Catalog.UpdateVariant))
	mux.Handle("DELETE /api/v1/variants/{id}", admin(d.Catalog.DeleteVariant))
	mux.Handle("GET /api/v1/variants/{id}/movements", staff(d.Stock.VariantMovements))

	// Stock movements: an append-only ledger (create + read, no update/delete).
	// Staff may record sale/return/restock; the service limits adjustment and
	// damaged to admins.
	mux.Handle("POST /api/v1/movements", staff(d.Stock.CreateMovement))
	mux.Handle("GET /api/v1/movements", staff(d.Stock.ListMovements))
	mux.Handle("GET /api/v1/movements/{id}", staff(d.Stock.GetMovement))

	// Reports (read-only)
	mux.Handle("GET /api/v1/reports/summary", staff(d.Reports.Summary))
	mux.Handle("GET /api/v1/reports/low-stock", staff(d.Reports.LowStock))
	mux.Handle("GET /api/v1/reports/top-sellers", staff(d.Reports.TopSellers))
	mux.Handle("GET /api/v1/reports/sales-by-day", staff(d.Reports.SalesByDay))

	return httpx.Chain(jsonFallback(mux),
		middleware.RequestID,
		middleware.Recoverer(d.Logger),
		middleware.Logger(d.Logger),
		middleware.CORS(d.CORSOrigins),
	)
}
