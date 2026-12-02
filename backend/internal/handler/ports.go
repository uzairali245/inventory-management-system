package handler

//go:generate mockgen -source=ports.go -destination=mocks/mocks.go -package=mocks

import (
	"context"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// AuthService is implemented by *service.AuthService.
type AuthService interface {
	Login(ctx context.Context, email, password string) (service.Session, error)
	Refresh(ctx context.Context, refreshToken string) (service.Session, error)
	Logout(ctx context.Context, refreshToken string) error
}

// CatalogService is implemented by *service.CatalogService.
type CatalogService interface {
	ListCategories(ctx context.Context) ([]domain.Category, error)
	CreateCategory(ctx context.Context, actor domain.Principal, name string) (domain.Category, error)
	RenameCategory(ctx context.Context, actor domain.Principal, id uuid.UUID, name string) (domain.Category, error)
	DeleteCategory(ctx context.Context, actor domain.Principal, id uuid.UUID) error

	ListProducts(ctx context.Context, f domain.ProductFilter, p domain.Page) ([]domain.ProductListItem, int, error)
	GetProduct(ctx context.Context, id uuid.UUID) (domain.ProductDetail, error)
	CreateProduct(ctx context.Context, actor domain.Principal, in service.CreateProductInput) (domain.Product, error)
	UpdateProduct(ctx context.Context, actor domain.Principal, id uuid.UUID, in service.UpdateProductInput) (domain.Product, error)
	ArchiveProduct(ctx context.Context, actor domain.Principal, id uuid.UUID) error

	ProductVariants(ctx context.Context, productID uuid.UUID) ([]domain.VariantStock, error)
	CreateVariant(ctx context.Context, actor domain.Principal, productID uuid.UUID, in service.CreateVariantInput) (domain.VariantStock, error)
	GetVariant(ctx context.Context, id uuid.UUID) (domain.VariantStock, error)
	ListVariants(ctx context.Context, f domain.VariantFilter, p domain.Page) ([]domain.Variant, int, error)
	UpdateVariant(ctx context.Context, actor domain.Principal, id uuid.UUID, in service.UpdateVariantInput) (domain.VariantStock, error)
	DeleteVariant(ctx context.Context, actor domain.Principal, id uuid.UUID) error
}

// StockService is implemented by *service.StockService.
type StockService interface {
	RecordMovement(ctx context.Context, actor domain.Principal, in service.RecordMovementInput) (service.MovementResult, error)
	GetMovement(ctx context.Context, id uuid.UUID) (domain.Movement, error)
	ListMovements(ctx context.Context, f domain.MovementFilter, p domain.Page) ([]domain.Movement, int, error)
	VariantMovements(ctx context.Context, variantID uuid.UUID, p domain.Page) ([]domain.Movement, int, error)
}

// ReportService is implemented by *service.ReportService.
type ReportService interface {
	Summary(ctx context.Context) (domain.Summary, error)
	LowStock(ctx context.Context) ([]domain.LowStockItem, error)
	TopSellers(ctx context.Context, period domain.Period, groupBy domain.GroupBy, limit int) ([]domain.TopSeller, error)
	DailySales(ctx context.Context, period domain.Period) ([]domain.DailySales, error)
}

// UserService is implemented by *service.UserService.
type UserService interface {
	Get(ctx context.Context, id uuid.UUID) (domain.User, error)
	List(ctx context.Context, actor domain.Principal, p domain.Page) ([]domain.User, int, error)
	Create(ctx context.Context, actor domain.Principal, in service.CreateUserInput) (domain.User, error)
	Update(ctx context.Context, actor domain.Principal, id uuid.UUID, in service.UpdateUserInput) (domain.User, error)
	Delete(ctx context.Context, actor domain.Principal, id uuid.UUID) error
}
