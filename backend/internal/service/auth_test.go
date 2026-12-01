package service_test

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/service/mocks"
)

var _ = Describe("AuthService", func() {
	var (
		ctrl     *gomock.Controller
		users    *mocks.MockUserRepository
		sessions *mocks.MockSessionRepository
		tokens   *mocks.MockTokenIssuer
		svc      *service.AuthService
		ctx      context.Context
		user     domain.User
	)

	const password = "Correct-Horse-1"
	hash, _ := auth.HashPassword(password)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		users = mocks.NewMockUserRepository(ctrl)
		sessions = mocks.NewMockSessionRepository(ctrl)
		tokens = mocks.NewMockTokenIssuer(ctrl)
		svc = service.NewAuthService(users, sessions, tokens, 7*24*time.Hour)
		ctx = context.Background()
		user = domain.User{ID: uuid.New(), Email: "staff@example.com", PasswordHash: hash, Role: domain.RoleStaff}
	})

	Describe("Login", func() {
		Context("with correct credentials", func() {
			It("stores a hashed refresh token and returns both tokens", func() {
				users.EXPECT().GetByEmail(ctx, "staff@example.com").Return(user, nil)
				var storedHash string
				sessions.EXPECT().Create(ctx, user.ID, gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, _ uuid.UUID, h string, exp time.Time) error {
						storedHash = h
						Expect(exp).To(BeTemporally("~", time.Now().Add(7*24*time.Hour), time.Minute))
						return nil
					})
				tokens.EXPECT().Issue(user.ID, domain.RoleStaff).Return("access.jwt", time.Now().Add(15*time.Minute), nil)

				// Email is normalised before lookup.
				s, err := svc.Login(ctx, "  Staff@Example.com ", password)
				Expect(err).NotTo(HaveOccurred())
				Expect(s.AccessToken).To(Equal("access.jwt"))
				Expect(s.RefreshToken).NotTo(BeEmpty())
				Expect(storedHash).To(Equal(auth.HashRefreshToken(s.RefreshToken)))
				Expect(s.User.ID).To(Equal(user.ID))
			})
		})

		Context("with a wrong password", func() {
			It("returns ErrInvalidCredentials and starts no session", func() {
				users.EXPECT().GetByEmail(ctx, gomock.Any()).Return(user, nil)
				_, err := svc.Login(ctx, user.Email, "wrong-password")
				Expect(err).To(MatchError(domain.ErrInvalidCredentials))
			})
		})

		Context("with an unknown email", func() {
			It("returns the same ErrInvalidCredentials (no user enumeration)", func() {
				users.EXPECT().GetByEmail(ctx, gomock.Any()).Return(domain.User{}, domain.ErrNotFound)
				_, err := svc.Login(ctx, "nobody@example.com", password)
				Expect(err).To(MatchError(domain.ErrInvalidCredentials))
			})
		})

		Context("when the database fails", func() {
			It("returns a wrapped error, not invalid credentials", func() {
				users.EXPECT().GetByEmail(ctx, gomock.Any()).Return(domain.User{}, errors.New("db down"))
				_, err := svc.Login(ctx, user.Email, password)
				Expect(err).To(HaveOccurred())
				Expect(err).NotTo(MatchError(domain.ErrInvalidCredentials))
			})
		})
	})

	Describe("Refresh", func() {
		It("rotates the token: looks up the old hash, stores a new one", func() {
			sessions.EXPECT().Rotate(ctx, auth.HashRefreshToken("old-token"), gomock.Any(), gomock.Any()).
				Return(user, nil)
			tokens.EXPECT().Issue(user.ID, user.Role).Return("new.jwt", time.Now().Add(15*time.Minute), nil)

			s, err := svc.Refresh(ctx, "old-token")
			Expect(err).NotTo(HaveOccurred())
			Expect(s.AccessToken).To(Equal("new.jwt"))
			Expect(s.RefreshToken).NotTo(Equal("old-token"))
		})

		It("rejects a missing token without touching the database", func() {
			_, err := svc.Refresh(ctx, "")
			Expect(err).To(MatchError(domain.ErrUnauthenticated))
		})

		It("passes through reuse detection", func() {
			sessions.EXPECT().Rotate(ctx, gomock.Any(), gomock.Any(), gomock.Any()).
				Return(domain.User{}, domain.ErrRefreshTokenReused)
			_, err := svc.Refresh(ctx, "stolen-token")
			Expect(err).To(MatchError(domain.ErrRefreshTokenReused))
		})
	})

	Describe("Logout", func() {
		It("revokes the token by hash", func() {
			sessions.EXPECT().Revoke(ctx, auth.HashRefreshToken("tok")).Return(nil)
			Expect(svc.Logout(ctx, "tok")).To(Succeed())
		})

		It("is a no-op without a token", func() {
			Expect(svc.Logout(ctx, "")).To(Succeed())
		})
	})
})
