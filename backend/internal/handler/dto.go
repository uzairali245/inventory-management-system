package handler

import (
	"time"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// UserResponse is the public view of a user (never includes the password hash).
type UserResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toUserResponse(u domain.User) UserResponse {
	return UserResponse{
		ID: u.ID.String(), Email: u.Email, Name: u.Name, Role: string(u.Role),
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

// LoginRequest is the body of POST /sessions.
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=72"`
}

// SessionResponse is returned by login and refresh. The refresh token is set
// as an httpOnly cookie, never in the body.
type SessionResponse struct {
	AccessToken string       `json:"access_token"`
	TokenType   string       `json:"token_type"`
	ExpiresIn   int          `json:"expires_in"`
	ExpiresAt   time.Time    `json:"expires_at"`
	User        UserResponse `json:"user"`
}

// CreateUserRequest is the body of POST /users.
type CreateUserRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Name     string `json:"name" validate:"notblank,max=100"`
	Password string `json:"password" validate:"required,min=8,max=72"`
	Role     string `json:"role" validate:"omitempty,oneof=admin staff"`
}

// UpdateUserRequest is the body of PATCH /users/{id}; omitted fields are unchanged.
type UpdateUserRequest struct {
	Email    *string `json:"email" validate:"omitnil,email,max=254"`
	Name     *string `json:"name" validate:"omitnil,notblank,max=100"`
	Password *string `json:"password" validate:"omitnil,min=8,max=72"`
	Role     *string `json:"role" validate:"omitnil,oneof=admin staff"`
}
