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

// TokenIssuer issues access tokens.
type TokenIssuer interface {
	Issue(userID uuid.UUID, role domain.Role) (string, time.Time, error)
}
