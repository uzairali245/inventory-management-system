package handler

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"

	"github.com/google/uuid"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/middleware"
)

// writeError maps domain errors to HTTP responses. Anything unrecognised is
// logged and returned as a generic 500.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		verr *domain.ValidationError
		cerr *domain.ConflictError
		ferr *domain.ForbiddenError
		serr *domain.InsufficientStockError
	)
	switch {
	case errors.As(err, &verr):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation_failed", "one or more fields are invalid", verr.Fields)
	case errors.Is(err, domain.ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password", nil)
	case errors.Is(err, domain.ErrRefreshTokenReused):
		httpx.WriteError(w, http.StatusUnauthorized, "refresh_token_reused", "session revoked, please log in again", nil)
	case errors.Is(err, domain.ErrUnauthenticated):
		httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "authentication required", nil)
	case errors.As(err, &ferr):
		httpx.WriteError(w, http.StatusForbidden, "forbidden", ferr.Message, nil)
	case errors.Is(err, domain.ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "you do not have permission to do this", nil)
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "resource not found", nil)
	case errors.As(err, &serr):
		httpx.WriteError(w, http.StatusConflict, "insufficient_stock", serr.Error(),
			map[string]int{"available": serr.Available, "requested": serr.Requested})
	case errors.As(err, &cerr):
		httpx.WriteError(w, http.StatusConflict, cerr.Code, cerr.Message, cerr.Details)
	case errors.Is(err, domain.ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "conflict", "conflict", nil)
	default:
		slog.ErrorContext(r.Context(), "unhandled error",
			"err", err, "method", r.Method, "path", r.URL.Path,
			"request_id", middleware.GetRequestID(r.Context()))
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error", nil)
	}
}

// extraValidator is implemented by requests with checks that struct tags
// cannot express (money, optional/nullable fields). It adds to fields.
type extraValidator interface {
	validateExtra(fields map[string]string)
}

// decodeAndValidate reads a JSON body into dst and validates it, writing a
// 400 (bad JSON) or 422 (invalid fields) response on failure.
func decodeAndValidate(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return false
	}
	fields := map[string]string{}
	if err := httpx.Validate(dst); err != nil {
		var verr *domain.ValidationError
		if !errors.As(err, &verr) {
			writeError(w, r, err)
			return false
		}
		maps.Copy(fields, verr.Fields)
	}
	if ev, ok := dst.(extraValidator); ok {
		ev.validateExtra(fields)
	}
	if len(fields) > 0 {
		writeError(w, r, &domain.ValidationError{Fields: fields})
		return false
	}
	return true
}

// pathID parses the {id} path value. Malformed IDs are reported as 404,
// since no such resource can exist.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "resource not found", nil)
		return uuid.Nil, false
	}
	return id, true
}

// principal returns the caller set by the Authenticate middleware.
func principal(r *http.Request) domain.Principal {
	p, _ := middleware.PrincipalFrom(r.Context())
	return p
}

// mergeValidation combines validation errors from several parsers into one.
func mergeValidation(errs ...error) error {
	fields := map[string]string{}
	for _, err := range errs {
		if err == nil {
			continue
		}
		var verr *domain.ValidationError
		if !errors.As(err, &verr) {
			return err
		}
		maps.Copy(fields, verr.Fields)
	}
	if len(fields) == 0 {
		return nil
	}
	return &domain.ValidationError{Fields: fields}
}
