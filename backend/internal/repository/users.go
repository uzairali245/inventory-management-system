package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// UserRepo stores users.
type UserRepo struct {
	q *dbgen.Queries
}

// NewUserRepo creates a UserRepo.
func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{q: dbgen.New(pool)}
}

// UserUpdate holds optional changes; nil fields are left unchanged.
type UserUpdate struct {
	Email        *string
	Name         *string
	Role         *domain.Role
	PasswordHash *string
}

func toDomainUser(u dbgen.User) domain.User {
	return domain.User{
		ID:           u.ID,
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
		Name:         u.Name,
		Role:         domain.Role(u.Role),
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}
}

func userWriteErr(err error) error {
	if code, constraint := pgCode(err); code == pgUniqueViolation && constraint == "users_email_key" {
		return &domain.ConflictError{Code: "email_taken", Message: "a user with this email already exists"}
	}
	return notFound(err)
}

// Create inserts a user.
func (r *UserRepo) Create(ctx context.Context, u domain.User) (domain.User, error) {
	row, err := r.q.CreateUser(ctx, dbgen.CreateUserParams{
		Email: u.Email, PasswordHash: u.PasswordHash, Name: u.Name, Role: string(u.Role),
	})
	if err != nil {
		return domain.User{}, userWriteErr(err)
	}
	return toDomainUser(row), nil
}

// GetByID returns a user or domain.ErrNotFound.
func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	row, err := r.q.GetUserByID(ctx, id)
	if err != nil {
		return domain.User{}, notFound(err)
	}
	return toDomainUser(row), nil
}

// GetByEmail returns a user (case-insensitive email) or domain.ErrNotFound.
func (r *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		return domain.User{}, notFound(err)
	}
	return toDomainUser(row), nil
}

// List returns a page of users, newest first, and the total count.
func (r *UserRepo) List(ctx context.Context, p domain.Page) ([]domain.User, int, error) {
	rows, err := r.q.ListUsers(ctx, dbgen.ListUsersParams{Lim: int32(p.Limit), Off: int32(p.Offset())})
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	total, err := r.q.CountUsers(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	users := make([]domain.User, len(rows))
	for i, row := range rows {
		users[i] = toDomainUser(row)
	}
	return users, int(total), nil
}

// Update applies a partial update.
func (r *UserRepo) Update(ctx context.Context, id uuid.UUID, upd UserUpdate) (domain.User, error) {
	var role *string
	if upd.Role != nil {
		s := string(*upd.Role)
		role = &s
	}
	row, err := r.q.UpdateUser(ctx, dbgen.UpdateUserParams{
		ID: id, Email: upd.Email, Name: upd.Name, Role: role, PasswordHash: upd.PasswordHash,
	})
	if err != nil {
		return domain.User{}, userWriteErr(err)
	}
	return toDomainUser(row), nil
}

// Delete removes a user. Their stock movements are kept with user_id = NULL.
func (r *UserRepo) Delete(ctx context.Context, id uuid.UUID) error {
	n, err := r.q.DeleteUser(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
