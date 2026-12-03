package handler

import (
	"net/http"
	"net/url"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/httpx"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

// UserHandler serves /users endpoints.
type UserHandler struct {
	svc UserService
}

// NewUserHandler creates a UserHandler.
func NewUserHandler(svc UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

// Me handles GET /api/v1/users/me.
//
//	@Summary	Current user
//	@Tags		Users
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	httpx.DataResponse[handler.UserResponse]
//	@Failure	401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Router		/users/me [get]
func (h *UserHandler) Me(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.Get(r.Context(), principal(r).UserID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[UserResponse]{Data: toUserResponse(u)})
}

// List handles GET /api/v1/users.
//
//	@Summary		List users
//	@Description	Admin only. Newest first.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int	false	"Page (1-based)"	minimum(1)	default(1)
//	@Param			limit	query		int	false	"Items per page"	minimum(1)	maximum(100)	default(20)
//	@Success		200		{object}	httpx.ListResponse[handler.UserResponse]
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/users [get]
func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	users, total, err := h.svc.List(r.Context(), principal(r), page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]UserResponse, len(users))
	for i, u := range users {
		out[i] = toUserResponse(u)
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ListResponse[UserResponse]{
		Data: out,
		Meta: httpx.Meta{Page: page.Page, Limit: page.Limit, Total: total},
	})
}

// Get handles GET /api/v1/users/{id}.
//
//	@Summary		Get a user
//	@Description	Admin only.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"User ID"	format(uuid)
//	@Success		200	{object}	httpx.DataResponse[handler.UserResponse]
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403	{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/users/{id} [get]
func (h *UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[UserResponse]{Data: toUserResponse(u)})
}

// Create handles POST /api/v1/users.
//
//	@Summary		Create a user
//	@Description	Admin only. Role defaults to staff. Duplicate email: 409 `email_taken`.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		handler.CreateUserRequest	true	"New user"
//	@Success		201		{object}	httpx.DataResponse[handler.UserResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/users [post]
func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	u, err := h.svc.Create(r.Context(), principal(r), service.CreateUserInput{
		Email: req.Email, Name: req.Name, Password: req.Password, Role: domain.Role(req.Role),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/users/"+url.PathEscape(u.ID.String()))
	httpx.WriteJSON(w, http.StatusCreated, httpx.DataResponse[UserResponse]{Data: toUserResponse(u)})
}

// Update handles PATCH /api/v1/users/{id}.
//
//	@Summary		Update a user
//	@Description	Admin only. Omitted fields are unchanged. Admins cannot change their own role. Changing the password or role ends that user's sessions.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"User ID"	format(uuid)
//	@Param			body	body		handler.UpdateUserRequest	true	"Fields to change"
//	@Success		200		{object}	httpx.DataResponse[handler.UserResponse]
//	@Failure		400		{object}	httpx.ErrorBody	"Malformed JSON"
//	@Failure		401		{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403		{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404		{object}	httpx.ErrorBody	"Not found"
//	@Failure		409		{object}	httpx.ErrorBody	"Conflict (see error.code)"
//	@Failure		422		{object}	httpx.ErrorBody	"Validation failed (see error.details)"
//	@Router			/users/{id} [patch]
func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req UpdateUserRequest
	if !decodeAndValidate(w, r, &req) {
		return
	}
	in := service.UpdateUserInput{Email: req.Email, Name: req.Name, Password: req.Password}
	if req.Role != nil {
		role := domain.Role(*req.Role)
		in.Role = &role
	}
	u, err := h.svc.Update(r.Context(), principal(r), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.DataResponse[UserResponse]{Data: toUserResponse(u)})
}

// Delete handles DELETE /api/v1/users/{id}.
//
//	@Summary		Delete a user
//	@Description	Admin only. Admins cannot delete themselves. Their stock movements are kept.
//	@Tags			Users
//	@Security		BearerAuth
//	@Param			id	path	string	true	"User ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	httpx.ErrorBody	"Not logged in, or token invalid/expired"
//	@Failure		403	{object}	httpx.ErrorBody	"Wrong role"
//	@Failure		404	{object}	httpx.ErrorBody	"Not found"
//	@Router			/users/{id} [delete]
func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), principal(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
