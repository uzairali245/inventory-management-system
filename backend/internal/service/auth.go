package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

// Session is what a successful login or refresh hands back to the client.
type Session struct {
	User             domain.User
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// AuthService handles login, refresh-token rotation and logout.
type AuthService struct {
	users      UserRepository
	sessions   SessionRepository
	tokens     TokenIssuer
	refreshTTL time.Duration
	now        func() time.Time
}

// NewAuthService creates an AuthService.
func NewAuthService(users UserRepository, sessions SessionRepository, tokens TokenIssuer, refreshTTL time.Duration) *AuthService {
	return &AuthService{users: users, sessions: sessions, tokens: tokens, refreshTTL: refreshTTL, now: time.Now}
}

// Login verifies credentials and starts a session. Unknown emails and wrong
// passwords return the same error after the same amount of work.
func (s *AuthService) Login(ctx context.Context, email, password string) (Session, error) {
	u, err := s.users.GetByEmail(ctx, normaliseEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		auth.BurnPasswordCheck(password)
		return Session{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("load user: %w", err)
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		return Session{}, domain.ErrInvalidCredentials
	}

	refresh, hash, err := auth.NewRefreshToken()
	if err != nil {
		return Session{}, fmt.Errorf("generate refresh token: %w", err)
	}
	refreshExp := s.now().Add(s.refreshTTL)
	if err := s.sessions.Create(ctx, u.ID, hash, refreshExp); err != nil {
		return Session{}, fmt.Errorf("store refresh token: %w", err)
	}
	return s.session(u, refresh, refreshExp)
}

// Refresh rotates a refresh token: the old one stops working and a new
// access + refresh pair is returned. Presenting an already-rotated token
// revokes every session of that user.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if refreshToken == "" {
		return Session{}, domain.ErrUnauthenticated
	}
	next, nextHash, err := auth.NewRefreshToken()
	if err != nil {
		return Session{}, fmt.Errorf("generate refresh token: %w", err)
	}
	refreshExp := s.now().Add(s.refreshTTL)
	u, err := s.sessions.Rotate(ctx, auth.HashRefreshToken(refreshToken), nextHash, refreshExp)
	if err != nil {
		return Session{}, err
	}
	return s.session(u, next, refreshExp)
}

// Logout revokes the given refresh token. It is idempotent.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return s.sessions.Revoke(ctx, auth.HashRefreshToken(refreshToken))
}

func (s *AuthService) session(u domain.User, refresh string, refreshExp time.Time) (Session, error) {
	access, accessExp, err := s.tokens.Issue(u.ID, u.Role)
	if err != nil {
		return Session{}, fmt.Errorf("issue access token: %w", err)
	}
	return Session{
		User:             u,
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     refresh,
		RefreshExpiresAt: refreshExp,
	}, nil
}

func normaliseEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
