// Package domain holds core types and errors shared across layers. It has no
// dependencies on HTTP or the database.
package domain

import (
	"errors"
	"sort"
	"strings"
)

// Sentinel errors. Handlers map these to HTTP status codes.
var (
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("unauthenticated")
	ErrForbidden          = errors.New("forbidden")
	// ErrRefreshTokenReused means an already-rotated refresh token was presented:
	// likely theft, so every session for that user has been revoked.
	ErrRefreshTokenReused = errors.New("refresh token reuse detected")
)

// ConflictError is an ErrConflict with a machine-readable code and message,
// e.g. code "email_taken". Details, if set, is returned to the client.
type ConflictError struct {
	Code    string
	Message string
	Details any
}

func (e *ConflictError) Error() string { return e.Message }

// Unwrap lets errors.Is(err, ErrConflict) match.
func (e *ConflictError) Unwrap() error { return ErrConflict }

// ForbiddenError is an ErrForbidden with an explanation.
type ForbiddenError struct {
	Message string
}

func (e *ForbiddenError) Error() string { return e.Message }

// Unwrap lets errors.Is(err, ErrForbidden) match.
func (e *ForbiddenError) Unwrap() error { return ErrForbidden }

// ValidationError lists invalid fields (field name -> message).
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Fields[k])
	}
	return "validation failed: " + strings.Join(parts, ", ")
}
