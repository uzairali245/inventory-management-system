package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository/dbgen"
)

// SessionRepo stores refresh tokens (hashed).
type SessionRepo struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
	now  func() time.Time
}

// NewSessionRepo creates a SessionRepo.
func NewSessionRepo(pool *pgxpool.Pool) *SessionRepo {
	return &SessionRepo{pool: pool, q: dbgen.New(pool), now: time.Now}
}

// Create stores a new refresh token hash for the user.
func (r *SessionRepo) Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) error {
	_, err := r.q.CreateRefreshToken(ctx, dbgen.CreateRefreshTokenParams{
		UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt,
	})
	return err
}

// Rotate atomically swaps the refresh token oldHash for newHash and returns
// the token's user.
//
//   - unknown or expired token         -> domain.ErrUnauthenticated
//   - token already revoked (reused)   -> every session for the user is revoked,
//     then domain.ErrRefreshTokenReused
//
// The old row is locked (SELECT ... FOR UPDATE) so two concurrent refreshes
// with the same token cannot both succeed.
func (r *SessionRepo) Rotate(ctx context.Context, oldHash, newHash string, newExpiry time.Time) (domain.User, error) {
	var (
		user   domain.User
		reused bool
	)
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		tok, err := q.GetRefreshTokenByHashForUpdate(ctx, oldHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrUnauthenticated
		}
		if err != nil {
			return fmt.Errorf("load refresh token: %w", err)
		}
		if tok.RevokedAt != nil {
			// Reuse of a rotated token: assume theft, kill the whole family.
			if err := q.RevokeUserRefreshTokens(ctx, tok.UserID); err != nil {
				return fmt.Errorf("revoke user tokens: %w", err)
			}
			reused = true
			return nil // commit the revocation
		}
		if !tok.ExpiresAt.After(r.now()) {
			return domain.ErrUnauthenticated
		}
		if err := q.RevokeRefreshToken(ctx, tok.ID); err != nil {
			return fmt.Errorf("revoke refresh token: %w", err)
		}
		if _, err := q.CreateRefreshToken(ctx, dbgen.CreateRefreshTokenParams{
			UserID: tok.UserID, TokenHash: newHash, ExpiresAt: newExpiry,
		}); err != nil {
			return fmt.Errorf("create refresh token: %w", err)
		}
		u, err := q.GetUserByID(ctx, tok.UserID)
		if err != nil {
			return notFound(err)
		}
		user = toDomainUser(u)
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	if reused {
		return domain.User{}, domain.ErrRefreshTokenReused
	}
	return user, nil
}

// Revoke revokes a single refresh token by hash. Unknown tokens are ignored
// (logout is idempotent).
func (r *SessionRepo) Revoke(ctx context.Context, tokenHash string) error {
	return r.q.RevokeRefreshTokenByHash(ctx, tokenHash)
}

// RevokeAllForUser revokes every active refresh token of a user.
func (r *SessionRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	return r.q.RevokeUserRefreshTokens(ctx, userID)
}
