// Package router builds the stdlib http.ServeMux and registers all routes.
package router

import (
	"log/slog"
	"net/http"

	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/middleware"
)

// Deps are the dependencies needed to build the router.
type Deps struct {
	Logger      *slog.Logger
	CORSOrigins []string
	Health      *handler.HealthHandler
}

// New returns the fully wired root handler.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()

	// Ops (unversioned)
	mux.HandleFunc("GET /healthz", d.Health.Healthz)
	mux.HandleFunc("GET /readyz", d.Health.Readyz)

	// API v1 routes are registered here in later milestones, e.g.
	// mux.Handle("GET /api/v1/products", staff(h.ListProducts))

	return httpx.Chain(jsonFallback(mux),
		middleware.RequestID,
		middleware.Recoverer(d.Logger),
		middleware.Logger(d.Logger),
		middleware.CORS(d.CORSOrigins),
	)
}
