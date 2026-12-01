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

// UserService is implemented by *service.UserService.
type UserService interface {
	Get(ctx context.Context, id uuid.UUID) (domain.User, error)
	List(ctx context.Context, actor domain.Principal, p domain.Page) ([]domain.User, int, error)
	Create(ctx context.Context, actor domain.Principal, in service.CreateUserInput) (domain.User, error)
	Update(ctx context.Context, actor domain.Principal, id uuid.UUID, in service.UpdateUserInput) (domain.User, error)
	Delete(ctx context.Context, actor domain.Principal, id uuid.UUID) error
}
