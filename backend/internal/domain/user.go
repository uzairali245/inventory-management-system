package domain

import (
	"time"

	"github.com/google/uuid"
)

// Role controls what a user may do.
type Role string

// Roles. staff: read everything + sale/return/restock movements.
// admin: everything.
const (
	RoleAdmin Role = "admin"
	RoleStaff Role = "staff"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return r == RoleAdmin || r == RoleStaff }

// User is an account that can log in. PasswordHash never leaves the service layer.
type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	Name         string
	Role         Role
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Principal is the authenticated caller, taken from a verified access token.
type Principal struct {
	UserID uuid.UUID
	Role   Role
}

// IsAdmin reports whether the caller has the admin role.
func (p Principal) IsAdmin() bool { return p.Role == RoleAdmin }

// Page describes offset pagination for list queries.
type Page struct {
	Page  int
	Limit int
}

// Offset returns the SQL offset for the page.
func (p Page) Offset() int { return (p.Page - 1) * p.Limit }
