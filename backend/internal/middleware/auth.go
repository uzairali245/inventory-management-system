package middleware

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
)

// TokenVerifier verifies access tokens (implemented by *auth.TokenManager).
type TokenVerifier interface {
	Verify(token string) (domain.Principal, error)
}

const principalKey ctxKey = iota + 100

// WithPrincipal stores the authenticated caller in ctx.
func WithPrincipal(ctx context.Context, p domain.Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFrom returns the authenticated caller, if any.
func PrincipalFrom(ctx context.Context) (domain.Principal, bool) {
	p, ok := ctx.Value(principalKey).(domain.Principal)
	return p, ok
}

// Authenticate requires a valid "Authorization: Bearer <jwt>" header.
func Authenticate(v TokenVerifier) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, "missing bearer token")
				return
			}
			p, err := v.Verify(strings.TrimSpace(token))
			if err != nil {
				unauthorized(w, "invalid or expired access token")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// RequireRole allows only callers with one of the given roles. It must run
// after Authenticate.
func RequireRole(roles ...domain.Role) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				unauthorized(w, "authentication required")
				return
			}
			if !slices.Contains(roles, p.Role) {
				httpx.WriteError(w, http.StatusForbidden, "forbidden", "you do not have permission to do this", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="ims"`)
	httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", msg, nil)
}
