// Package service holds business rules. It depends on the small repository
// interfaces below (mocked in specs), never on pgx or HTTP.
package service

//go:generate mockgen -source=ports.go -destination=mocks/mocks.go -package=mocks

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

// UserRepository persists users.
type UserRepository interface {
	Create(ctx context.Context, u domain.User) (domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	List(ctx context.Context, p domain.Page) ([]domain.User, int, error)
	Update(ctx context.Context, id uuid.UUID, upd repository.UserUpdate) (domain.User, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// SessionRepository persists hashed refresh tokens.
type SessionRepository interface {
	Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) error
	Rotate(ctx context.Context, oldHash, newHash string, newExpiry time.Time) (domain.User, error)
	Revoke(ctx context.Context, tokenHash string) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
}

// CatalogRepository persists categories, products and colour variants.
type CatalogRepository interface {
	ListCategories(ctx context.Context) ([]domain.Category, error)
	CreateCategory(ctx context.Context, name string) (domain.Category, error)
	RenameCategory(ctx context.Context, id uuid.UUID, name string) (domain.Category, error)
	DeleteCategory(ctx context.Context, id uuid.UUID) error

	CreateProduct(ctx context.Context, p domain.Product) (domain.Product, error)
	GetProduct(ctx context.Context, id uuid.UUID) (domain.Product, error)
	ListProducts(ctx context.Context, f domain.ProductFilter, p domain.Page) ([]domain.ProductListItem, int, error)
	UpdateProduct(ctx context.Context, id uuid.UUID, u repository.ProductUpdate) (domain.Product, error)
	ArchiveProduct(ctx context.Context, id uuid.UUID) error
	ProductStock(ctx context.Context, productID uuid.UUID) ([]domain.VariantStock, error)

	CreateVariant(ctx context.Context, v domain.Variant) (domain.Variant, error)
	GetVariantStock(ctx context.Context, id uuid.UUID) (domain.VariantStock, error)
	ListVariants(ctx context.Context, f domain.VariantFilter, p domain.Page) ([]domain.Variant, int, error)
	UpdateVariant(ctx context.Context, id uuid.UUID, u repository.VariantUpdate) (domain.Variant, error)
	DeleteVariant(ctx context.Context, id uuid.UUID) error
}

// StockRepository persists the stock ledger. InVariantTx runs fn with the
// colour row locked, in one transaction.
type StockRepository interface {
	InVariantTx(ctx context.Context, ref domain.VariantRef,
		fn func(ctx context.Context, tx repository.StockTx, v domain.Variant) error) error
	GetMovement(ctx context.Context, id uuid.UUID) (domain.Movement, error)
	ListMovements(ctx context.Context, f domain.MovementFilter, p domain.Page) ([]domain.Movement, int, error)
	VariantExists(ctx context.Context, id uuid.UUID) (bool, error)
}

// ReportRepository runs read-only report queries.
type ReportRepository interface {
	Summary(ctx context.Context) (domain.Summary, error)
	LowStock(ctx context.Context) ([]domain.LowStockItem, error)
	TopColours(ctx context.Context, since time.Time, limit int) ([]domain.TopSeller, error)
	TopProducts(ctx context.Context, since time.Time, limit int) ([]domain.TopSeller, error)
	DailySales(ctx context.Context, since time.Time) ([]domain.DailySales, error)
}

// TokenIssuer issues access tokens.
type TokenIssuer interface {
	Issue(userID uuid.UUID, role domain.Role) (string, time.Time, error)
}
