package handler_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler"
	"github.com/uzairali245/inventory-management-system/backend/internal/handler/mocks"
	"github.com/uzairali245/inventory-management-system/backend/internal/router"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
)

var _ = Describe("Auth & user endpoints", func() {
	var (
		ctrl       *gomock.Controller
		authSvc    *mocks.MockAuthService
		userSvc    *mocks.MockUserService
		srv        http.Handler
		adminToken string
		staffToken string
		adminID    uuid.UUID
		staffID    uuid.UUID
		someone    domain.User
	)

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		authSvc = mocks.NewMockAuthService(ctrl)
		userSvc = mocks.NewMockUserService(ctrl)

		tm, err := auth.NewTokenManager("handler-spec-secret-0123456789abcdef", 15*time.Minute)
		Expect(err).NotTo(HaveOccurred())
		adminID, staffID = uuid.New(), uuid.New()
		adminToken, _, _ = tm.Issue(adminID, domain.RoleAdmin)
		staffToken, _, _ = tm.Issue(staffID, domain.RoleStaff)

		srv = router.New(router.Deps{
			Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
			CORSOrigins: []string{"http://localhost:3000"},
			Tokens:      tm,
			Health:      handler.NewHealthHandler(fakePinger{}),
			Auth:        handler.NewAuthHandler(authSvc, handler.CookieConfig{Secure: true}),
			Users:       handler.NewUserHandler(userSvc),
		})

		someone = domain.User{
			ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Email: "someone@example.com",
			Name: "Someone", Role: domain.RoleStaff, PasswordHash: "secret-hash", CreatedAt: created, UpdatedAt: created,
		}
	})

	type reqOpt func(*http.Request)
	withToken := func(t string) reqOpt { return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+t) } }
	withCookie := func(v string) reqOpt {
		return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: handler.RefreshCookieName, Value: v}) }
	}
	do := func(method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, rdr)
		for _, o := range opts {
			o(req)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	refreshCookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == handler.RefreshCookieName {
				return c
			}
		}
		return nil
	}

	session := func() service.Session {
		return service.Session{
			User: someone, AccessToken: "access.jwt", AccessExpiresAt: time.Now().Add(15 * time.Minute),
			RefreshToken: "refresh-opaque", RefreshExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		}
	}

	Describe("POST /api/v1/sessions (login)", func() {
		It("returns 201, the access token, and the refresh token only as a secure httpOnly cookie", func() {
			authSvc.EXPECT().Login(gomock.Any(), "someone@example.com", "Password-123").Return(session(), nil)

			rec := do("POST", "/api/v1/sessions", `{"email":"someone@example.com","password":"Password-123"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusCreated))
			Expect(rec.Body.String()).To(ContainSubstring(`"access_token":"access.jwt"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"token_type":"Bearer"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"expires_in":900`))
			Expect(rec.Body.String()).NotTo(ContainSubstring("refresh-opaque"))
			Expect(rec.Body.String()).NotTo(ContainSubstring("secret-hash"))
			Expect(rec.Header().Get("Cache-Control")).To(Equal("no-store"))

			c := refreshCookie(rec)
			Expect(c).NotTo(BeNil())
			Expect(c.Value).To(Equal("refresh-opaque"))
			Expect(c.HttpOnly).To(BeTrue())
			Expect(c.Secure).To(BeTrue())
			Expect(c.SameSite).To(Equal(http.SameSiteStrictMode))
			Expect(c.Path).To(Equal("/api/v1/sessions"))
		})

		It("returns 401 invalid_credentials and sets no cookie on bad credentials", func() {
			authSvc.EXPECT().Login(gomock.Any(), gomock.Any(), gomock.Any()).Return(service.Session{}, domain.ErrInvalidCredentials)
			rec := do("POST", "/api/v1/sessions", `{"email":"someone@example.com","password":"nope"}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"invalid_credentials","message":"invalid email or password"}}`))
			Expect(refreshCookie(rec)).To(BeNil())
		})

		It("returns 400 for malformed JSON", func() {
			rec := do("POST", "/api/v1/sessions", `{"email":`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusBadRequest))
			Expect(rec.Body.String()).To(ContainSubstring(`"invalid_json"`))
		})

		It("returns 400 for unknown fields", func() {
			rec := do("POST", "/api/v1/sessions", `{"email":"a@b.co","password":"x","admin":true}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusBadRequest))
		})

		It("returns 422 with per-field details for invalid input", func() {
			rec := do("POST", "/api/v1/sessions", `{"email":"not-an-email","password":""}`)
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{
				"code":"validation_failed","message":"one or more fields are invalid",
				"details":{"email":"must be a valid email address","password":"is required"}}}`))
		})
	})

	Describe("POST /api/v1/sessions/refresh", func() {
		It("rotates using the cookie and sets the new refresh cookie", func() {
			authSvc.EXPECT().Refresh(gomock.Any(), "old-refresh").Return(session(), nil)
			rec := do("POST", "/api/v1/sessions/refresh", "", withCookie("old-refresh"))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(refreshCookie(rec).Value).To(Equal("refresh-opaque"))
		})

		It("clears the cookie and returns 401 refresh_token_reused on reuse", func() {
			authSvc.EXPECT().Refresh(gomock.Any(), "stolen").Return(service.Session{}, domain.ErrRefreshTokenReused)
			rec := do("POST", "/api/v1/sessions/refresh", "", withCookie("stolen"))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
			Expect(rec.Body.String()).To(ContainSubstring(`"refresh_token_reused"`))
			Expect(refreshCookie(rec).MaxAge).To(Equal(-1))
		})

		It("returns 401 without a cookie", func() {
			authSvc.EXPECT().Refresh(gomock.Any(), "").Return(service.Session{}, domain.ErrUnauthenticated)
			rec := do("POST", "/api/v1/sessions/refresh", "")
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
		})
	})

	Describe("DELETE /api/v1/sessions/current (logout)", func() {
		It("revokes the cookie's token, clears it and returns 204", func() {
			authSvc.EXPECT().Logout(gomock.Any(), "refresh-opaque").Return(nil)
			rec := do("DELETE", "/api/v1/sessions/current", "", withCookie("refresh-opaque"))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusNoContent))
			Expect(rec.Body.Len()).To(BeZero())
			Expect(refreshCookie(rec).MaxAge).To(Equal(-1))
		})
	})

	Describe("GET /api/v1/users/me", func() {
		It("returns the caller without the password hash", func() {
			me := someone
			me.ID = staffID
			userSvc.EXPECT().Get(gomock.Any(), staffID).Return(me, nil)
			rec := do("GET", "/api/v1/users/me", "", withToken(staffToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(`{"data":{
				"id":"` + staffID.String() + `","email":"someone@example.com","name":"Someone","role":"staff",
				"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:04:05Z"}}`))
		})

		It("returns 401 without a token", func() {
			Expect(do("GET", "/api/v1/users/me", "").Result()).To(HaveHTTPStatus(http.StatusUnauthorized))
		})

		It("returns 401 for a forged token", func() {
			Expect(do("GET", "/api/v1/users/me", "", withToken("forged.token.value")).Result()).
				To(HaveHTTPStatus(http.StatusUnauthorized))
		})
	})

	Describe("user management (admin only)", func() {
		DescribeTable("returns 403 for staff",
			func(method, path, body string) {
				rec := do(method, path, body, withToken(staffToken))
				Expect(rec.Result()).To(HaveHTTPStatus(http.StatusForbidden))
			},
			Entry("list", "GET", "/api/v1/users", ""),
			Entry("create", "POST", "/api/v1/users", `{"email":"x@y.co","name":"X","password":"Password-123"}`),
			Entry("get", "GET", "/api/v1/users/"+uuid.NewString(), ""),
			Entry("update", "PATCH", "/api/v1/users/"+uuid.NewString(), `{"name":"X"}`),
			Entry("delete", "DELETE", "/api/v1/users/"+uuid.NewString(), ""),
		)

		It("lists users with pagination meta", func() {
			userSvc.EXPECT().List(gomock.Any(), domain.Principal{UserID: adminID, Role: domain.RoleAdmin}, domain.Page{Page: 2, Limit: 5}).
				Return([]domain.User{someone}, 6, nil)
			rec := do("GET", "/api/v1/users?page=2&limit=5", "", withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
			Expect(rec.Body.String()).To(ContainSubstring(`"meta":{"page":2,"limit":5,"total":6}`))
			Expect(rec.Body.String()).To(ContainSubstring(`"email":"someone@example.com"`))
		})

		It("returns 422 for bad pagination params", func() {
			rec := do("GET", "/api/v1/users?page=0&limit=500", "", withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(ContainSubstring(`"page":"must be a positive integer"`))
			Expect(rec.Body.String()).To(ContainSubstring(`"limit":"must be between 1 and 100"`))
		})

		It("creates a user: 201 with a Location header", func() {
			userSvc.EXPECT().Create(gomock.Any(), gomock.Any(), service.CreateUserInput{
				Email: "someone@example.com", Name: "Someone", Password: "Password-123", Role: domain.RoleStaff,
			}).Return(someone, nil)
			rec := do("POST", "/api/v1/users",
				`{"email":"someone@example.com","name":"Someone","password":"Password-123","role":"staff"}`, withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusCreated))
			Expect(rec.Header().Get("Location")).To(Equal("/api/v1/users/" + someone.ID.String()))
		})

		It("validates new users", func() {
			rec := do("POST", "/api/v1/users", `{"email":"bad","name":"  ","password":"short","role":"owner"}`, withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusUnprocessableEntity))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{
				"code":"validation_failed","message":"one or more fields are invalid",
				"details":{"email":"must be a valid email address","name":"is required",
				           "password":"must be at least 8 characters","role":"must be one of: admin, staff"}}}`))
		})

		It("returns 409 email_taken for a duplicate email", func() {
			userSvc.EXPECT().Create(gomock.Any(), gomock.Any(), gomock.Any()).
				Return(domain.User{}, &domain.ConflictError{Code: "email_taken", Message: "a user with this email already exists"})
			rec := do("POST", "/api/v1/users", `{"email":"dup@example.com","name":"Dup","password":"Password-123"}`, withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusConflict))
			Expect(rec.Body.String()).To(ContainSubstring(`"code":"email_taken"`))
		})

		It("patches only the supplied fields", func() {
			userSvc.EXPECT().Update(gomock.Any(), gomock.Any(), someone.ID, service.UpdateUserInput{Name: ptr("New Name")}).
				Return(someone, nil)
			rec := do("PATCH", "/api/v1/users/"+someone.ID.String(), `{"name":"New Name"}`, withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusOK))
		})

		It("returns 403 with the reason when an admin changes their own role", func() {
			userSvc.EXPECT().Update(gomock.Any(), gomock.Any(), adminID, gomock.Any()).
				Return(domain.User{}, &domain.ForbiddenError{Message: "you cannot change your own role"})
			rec := do("PATCH", "/api/v1/users/"+adminID.String(), `{"role":"staff"}`, withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusForbidden))
			Expect(rec.Body.String()).To(ContainSubstring("you cannot change your own role"))
		})

		It("deletes a user with 204", func() {
			userSvc.EXPECT().Delete(gomock.Any(), gomock.Any(), someone.ID).Return(nil)
			rec := do("DELETE", "/api/v1/users/"+someone.ID.String(), "", withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusNoContent))
		})

		It("returns 404 for unknown and malformed IDs", func() {
			userSvc.EXPECT().Get(gomock.Any(), someone.ID).Return(domain.User{}, domain.ErrNotFound)
			Expect(do("GET", "/api/v1/users/"+someone.ID.String(), "", withToken(adminToken)).Result()).
				To(HaveHTTPStatus(http.StatusNotFound))
			Expect(do("GET", "/api/v1/users/not-a-uuid", "", withToken(adminToken)).Result()).
				To(HaveHTTPStatus(http.StatusNotFound))
		})

		It("hides internal errors behind a generic 500", func() {
			userSvc.EXPECT().Get(gomock.Any(), someone.ID).Return(domain.User{}, context.DeadlineExceeded)
			rec := do("GET", "/api/v1/users/"+someone.ID.String(), "", withToken(adminToken))
			Expect(rec.Result()).To(HaveHTTPStatus(http.StatusInternalServerError))
			Expect(rec.Body.String()).To(MatchJSON(`{"error":{"code":"internal_error","message":"internal server error"}}`))
		})
	})
})

func ptr[T any](v T) *T { return &v }
