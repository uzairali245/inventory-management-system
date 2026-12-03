// Command api runs the Hijab Inventory Management REST API.
//
//	@title			Hijab Inventory API
//	@version		1.0
//	@description	Stock tracking for hijab designs and their colours: each colour has its own barcode, and the ledger records units received, sold and left.
//	@description
//	@description	**Auth:** log in with `POST /sessions`, then click **Authorize** and enter `Bearer <access_token>`. Demo logins: `admin@example.com` / `Admin123!` and `staff@example.com` / `Staff123!`.
//	@description
//	@description				**Conventions:** single resources are `{"data": {...}}`, collections are `{"data": [...], "meta": {"page", "limit", "total"}}`, errors are `{"error": {"code", "message", "details"}}`. Money is a string with two decimals. Units sold and revenue are net of returns.
//	@BasePath					/api/v1
//	@accept						json
//	@produce					json
//
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				Enter "Bearer " followed by the access token from POST /sessions.
//
//	@tag.name					Sessions
//	@tag.description			Log in, refresh and log out. The refresh token travels in an httpOnly cookie.
//	@tag.name					Users
//	@tag.description			Your account, and user management (admin).
//	@tag.name					Categories
//	@tag.name					Products
//	@tag.description			Hijab designs. Writes are admin-only.
//	@tag.name					Variants
//	@tag.description			Colours of a design, each with its own SKU, barcode and stock.
//	@tag.name					Movements
//	@tag.description			The append-only stock ledger: restock, sale, return, adjustment, damaged.
//	@tag.name					Reports
//	@tag.description			Read-only dashboard figures.
//	@tag.name					Ops
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/uzairali245/inventory-management-system/backend/docs" // registers the generated OpenAPI spec
	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/config"
	"github.com/uzairali245/inventory-management-system/backend/internal/database"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/router"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(cfg.LogLevel)}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tokens, err := auth.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL)
	if err != nil {
		return err
	}

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	users := repository.NewUserRepo(pool)
	sessions := repository.NewSessionRepo(pool)
	authSvc := service.NewAuthService(users, sessions, tokens, cfg.RefreshTokenTTL)
	userSvc := service.NewUserService(users, sessions)
	catalogSvc := service.NewCatalogService(repository.NewCatalogRepo(pool))
	stockSvc := service.NewStockService(repository.NewStockRepo(pool))
	reportSvc := service.NewReportService(repository.NewReportRepo(pool))

	srv := &http.Server{
		Addr: cfg.Addr(),
		Handler: router.New(router.Deps{
			Logger:      logger,
			CORSOrigins: cfg.CORSOrigins,
			Tokens:      tokens,
			Swagger:     cfg.SwaggerEnabled,
			Health:      handler.NewHealthHandler(pool),
			Auth:        handler.NewAuthHandler(authSvc, handler.CookieConfig{Secure: cfg.CookieSecure}),
			Users:       handler.NewUserHandler(userSvc),
			Catalog:     handler.NewCatalogHandler(catalogSvc),
			Stock:       handler.NewStockHandler(stockSvc),
			Reports:     handler.NewReportHandler(reportSvc),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
