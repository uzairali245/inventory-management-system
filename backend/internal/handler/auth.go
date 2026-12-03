package handler

import (
	"net/http"
	"time"

	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// RefreshCookieName is the httpOnly cookie that carries the refresh token.
const RefreshCookieName = "ims_refresh"

// refreshCookiePath scopes the cookie to the session endpoints only, so it is
// not sent with every API call.
const refreshCookiePath = "/api/v1/sessions"

// CookieConfig controls refresh-cookie attributes.
type CookieConfig struct {
	Secure bool // true in production (HTTPS only)
}

// AuthHandler serves the /sessions endpoints.
type AuthHandler struct {
	svc    AuthService
	cookie CookieConfig
}

// NewAuthHandler creates an AuthHandler.
func NewAuthHandler(svc AuthService, cookie CookieConfig) *AuthHandler {
	return &AuthHandler{svc: svc, cookie: cookie}
}

// Login handles POST /api/v1/sessions.
//
//	@Summary		Log in
//	@Description	Returns a 15-minute access token and sets the refresh token as an httpOnly cookie (`ims_refresh`, path `/api/v1/sessions`). Wrong password and unknown email return the same 401.
//	@Tags			Sessions
//	@Accept			json
//	@Produce		json
//	@Param			body	body		handler.LoginRequest	true	"Credentials"
//	@Success		201		{object}	httpx.DataResponse[handler.SessionResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/sessions [post]
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	s, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.writeSession(w, http.StatusCreated, s)
}

// Refresh handles POST /api/v1/sessions/refresh.
//
//	@Summary		Rotate the refresh token
//	@Description	Uses the `ims_refresh` cookie. The old refresh token stops working; replaying it revokes every session of that user (401 `refresh_token_reused`).
//	@Tags			Sessions
//	@Produce		json
//	@Success		200	{object}	httpx.DataResponse[handler.SessionResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Router			/sessions/refresh [post]
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	s, err := h.svc.Refresh(r.Context(), refreshTokenFrom(r))
	if err != nil {
		h.clearCookie(w)
		writeError(w, r, err)
		return
	}
	h.writeSession(w, http.StatusOK, s)
}

// Logout handles DELETE /api/v1/sessions/current.
//
//	@Summary		Log out
//	@Description	Revokes the refresh token in the cookie and clears it. Idempotent.
//	@Tags			Sessions
//	@Success		204
//	@Router			/sessions/current [delete]
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Logout(r.Context(), refreshTokenFrom(r)); err != nil {
		writeError(w, r, err)
		return
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) writeSession(w http.ResponseWriter, status int, s service.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    s.RefreshToken,
		Path:     refreshCookiePath,
		Expires:  s.RefreshExpiresAt,
		MaxAge:   int(time.Until(s.RefreshExpiresAt).Seconds()),
		HttpOnly: true,
		Secure:   h.cookie.Secure,
		SameSite: http.SameSiteStrictMode,
	})
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, httpx.DataResponse[SessionResponse]{Data: SessionResponse{
		AccessToken: s.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(time.Until(s.AccessExpiresAt).Round(time.Second).Seconds()),
		ExpiresAt:   s.AccessExpiresAt,
		User:        toUserResponse(s.User),
	}})
}

func (h *AuthHandler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookie.Secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func refreshTokenFrom(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
