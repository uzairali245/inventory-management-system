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
	Role      string    `json:"role" enums:"admin,staff"`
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
	Email    string `json:"email" validate:"required,email,max=254" example:"admin@example.com"`
	Password string `json:"password" validate:"required,max=72" example:"Admin123!"`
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
	Email    string `json:"email" validate:"required,email,max=254" example:"new.staff@example.com"`
	Name     string `json:"name" validate:"notblank,max=100" example:"New Staff"`
	Password string `json:"password" validate:"required,min=8,max=72" example:"Password-123" minLength:"8"`
	Role     string `json:"role,omitempty" validate:"omitempty,oneof=admin staff" enums:"admin,staff" example:"staff" binding:"optional"`
}

// UpdateUserRequest is the body of PATCH /users/{id}; omitted fields are unchanged.
type UpdateUserRequest struct {
	Email    *string `json:"email,omitempty" validate:"omitnil,email,max=254" binding:"optional"`
	Name     *string `json:"name,omitempty" validate:"omitnil,notblank,max=100" binding:"optional"`
	Password *string `json:"password,omitempty" validate:"omitnil,min=8,max=72" binding:"optional"`
	Role     *string `json:"role,omitempty" validate:"omitnil,oneof=admin staff" enums:"admin,staff" binding:"optional"`
}
