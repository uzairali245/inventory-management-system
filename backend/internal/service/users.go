package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

// UserService manages user accounts. Route-level middleware already limits
// management to admins; the service re-checks so it is safe to call directly.
type UserService struct {
	users    UserRepository
	sessions SessionRepository
}

// NewUserService creates a UserService.
func NewUserService(users UserRepository, sessions SessionRepository) *UserService {
	return &UserService{users: users, sessions: sessions}
}

// CreateUserInput is a new account.
type CreateUserInput struct {
	Email    string
	Name     string
	Password string
	Role     domain.Role
}

// UpdateUserInput holds optional changes; nil fields are left as they are.
type UpdateUserInput struct {
	Email    *string
	Name     *string
	Password *string
	Role     *domain.Role
}

// Get returns a user by ID.
func (s *UserService) Get(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return s.users.GetByID(ctx, id)
}

// List returns a page of users and the total count.
func (s *UserService) List(ctx context.Context, actor domain.Principal, p domain.Page) ([]domain.User, int, error) {
	if !actor.IsAdmin() {
		return nil, 0, domain.ErrForbidden
	}
	return s.users.List(ctx, p)
}

// Create adds an account with a hashed password.
func (s *UserService) Create(ctx context.Context, actor domain.Principal, in CreateUserInput) (domain.User, error) {
	if !actor.IsAdmin() {
		return domain.User{}, domain.ErrForbidden
	}
	if in.Role == "" {
		in.Role = domain.RoleStaff
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}
	return s.users.Create(ctx, domain.User{
		Email:        normaliseEmail(in.Email),
		Name:         strings.TrimSpace(in.Name),
		PasswordHash: hash,
		Role:         in.Role,
	})
}

// Update changes an account. Admins cannot change their own role (which also
// guarantees at least one admin always remains). A password or role change
// ends the user's existing sessions.
func (s *UserService) Update(ctx context.Context, actor domain.Principal, id uuid.UUID, in UpdateUserInput) (domain.User, error) {
	if !actor.IsAdmin() {
		return domain.User{}, domain.ErrForbidden
	}
	current, err := s.users.GetByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	roleChanged := in.Role != nil && *in.Role != current.Role
	if roleChanged && id == actor.UserID {
		return domain.User{}, &domain.ForbiddenError{Message: "you cannot change your own role"}
	}

	upd := repository.UserUpdate{Name: trimPtr(in.Name), Role: in.Role}
	if in.Email != nil {
		e := normaliseEmail(*in.Email)
		upd.Email = &e
	}
	if in.Password != nil {
		hash, err := auth.HashPassword(*in.Password)
		if err != nil {
			return domain.User{}, fmt.Errorf("hash password: %w", err)
		}
		upd.PasswordHash = &hash
	}

	u, err := s.users.Update(ctx, id, upd)
	if err != nil {
		return domain.User{}, err
	}
	if in.Password != nil || roleChanged {
		if err := s.sessions.RevokeAllForUser(ctx, id); err != nil {
			return domain.User{}, fmt.Errorf("revoke sessions: %w", err)
		}
	}
	return u, nil
}

// Delete removes an account. Admins cannot delete themselves.
func (s *UserService) Delete(ctx context.Context, actor domain.Principal, id uuid.UUID) error {
	if !actor.IsAdmin() {
		return domain.ErrForbidden
	}
	if id == actor.UserID {
		return &domain.ForbiddenError{Message: "you cannot delete your own account"}
	}
	return s.users.Delete(ctx, id)
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
