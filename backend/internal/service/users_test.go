package service_test

import (
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
	"github.com/uzairali245/inventory-management-system/backend/internal/service"
	"github.com/uzairali245/inventory-management-system/backend/internal/service/mocks"
)

func ptr[T any](v T) *T { return &v }

var _ = Describe("UserService", func() {
	var (
		ctrl     *gomock.Controller
		users    *mocks.MockUserRepository
		sessions *mocks.MockSessionRepository
		svc      *service.UserService
		ctx      context.Context
		admin    domain.Principal
		staff    domain.Principal
		target   domain.User
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(GinkgoT())
		users = mocks.NewMockUserRepository(ctrl)
		sessions = mocks.NewMockSessionRepository(ctrl)
		svc = service.NewUserService(users, sessions)
		ctx = context.Background()
		admin = domain.Principal{UserID: uuid.New(), Role: domain.RoleAdmin}
		staff = domain.Principal{UserID: uuid.New(), Role: domain.RoleStaff}
		target = domain.User{ID: uuid.New(), Email: "t@example.com", Name: "Target", Role: domain.RoleStaff}
	})

	Describe("Create", func() {
		It("normalises input, hashes the password and defaults the role to staff", func() {
			users.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, u domain.User) (domain.User, error) {
				Expect(u.Email).To(Equal("new@example.com"))
				Expect(u.Name).To(Equal("New Person"))
				Expect(u.Role).To(Equal(domain.RoleStaff))
				Expect(u.PasswordHash).NotTo(Equal("Password-123"))
				Expect(auth.CheckPassword(u.PasswordHash, "Password-123")).To(BeTrue())
				u.ID = uuid.New()
				return u, nil
			})
			u, err := svc.Create(ctx, admin, service.CreateUserInput{
				Email: " New@Example.com", Name: " New Person ", Password: "Password-123",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(u.ID).NotTo(Equal(uuid.Nil))
		})

		It("surfaces a duplicate email as a conflict", func() {
			users.EXPECT().Create(ctx, gomock.Any()).
				Return(domain.User{}, &domain.ConflictError{Code: "email_taken", Message: "taken"})
			_, err := svc.Create(ctx, admin, service.CreateUserInput{Email: "a@b.co", Name: "A", Password: "Password-123"})
			Expect(err).To(MatchError(domain.ErrConflict))
		})

		It("is forbidden for staff", func() {
			_, err := svc.Create(ctx, staff, service.CreateUserInput{})
			Expect(err).To(MatchError(domain.ErrForbidden))
		})
	})

	Describe("Update", func() {
		It("applies a name change without ending sessions", func() {
			users.EXPECT().GetByID(ctx, target.ID).Return(target, nil)
			users.EXPECT().Update(ctx, target.ID, repository.UserUpdate{Name: ptr("Renamed")}).Return(target, nil)
			_, err := svc.Update(ctx, admin, target.ID, service.UpdateUserInput{Name: ptr("  Renamed ")})
			Expect(err).NotTo(HaveOccurred())
		})

		It("hashes a new password and ends the user's sessions", func() {
			users.EXPECT().GetByID(ctx, target.ID).Return(target, nil)
			users.EXPECT().Update(ctx, target.ID, gomock.Any()).DoAndReturn(
				func(_ context.Context, _ uuid.UUID, upd repository.UserUpdate) (domain.User, error) {
					Expect(upd.PasswordHash).NotTo(BeNil())
					Expect(auth.CheckPassword(*upd.PasswordHash, "New-Password-1")).To(BeTrue())
					return target, nil
				})
			sessions.EXPECT().RevokeAllForUser(ctx, target.ID).Return(nil)
			_, err := svc.Update(ctx, admin, target.ID, service.UpdateUserInput{Password: ptr("New-Password-1")})
			Expect(err).NotTo(HaveOccurred())
		})

		It("ends sessions when the role changes", func() {
			users.EXPECT().GetByID(ctx, target.ID).Return(target, nil)
			users.EXPECT().Update(ctx, target.ID, gomock.Any()).Return(target, nil)
			sessions.EXPECT().RevokeAllForUser(ctx, target.ID).Return(nil)
			_, err := svc.Update(ctx, admin, target.ID, service.UpdateUserInput{Role: ptr(domain.RoleAdmin)})
			Expect(err).NotTo(HaveOccurred())
		})

		It("does not let an admin change their own role", func() {
			self := domain.User{ID: admin.UserID, Role: domain.RoleAdmin}
			users.EXPECT().GetByID(ctx, admin.UserID).Return(self, nil)
			_, err := svc.Update(ctx, admin, admin.UserID, service.UpdateUserInput{Role: ptr(domain.RoleStaff)})
			Expect(err).To(MatchError(domain.ErrForbidden))
			Expect(err.Error()).To(ContainSubstring("own role"))
		})

		It("allows an admin to re-send their current role", func() {
			self := domain.User{ID: admin.UserID, Role: domain.RoleAdmin}
			users.EXPECT().GetByID(ctx, admin.UserID).Return(self, nil)
			users.EXPECT().Update(ctx, admin.UserID, gomock.Any()).Return(self, nil)
			_, err := svc.Update(ctx, admin, admin.UserID, service.UpdateUserInput{Role: ptr(domain.RoleAdmin)})
			Expect(err).NotTo(HaveOccurred())
		})

		It("returns not found for unknown users", func() {
			users.EXPECT().GetByID(ctx, target.ID).Return(domain.User{}, domain.ErrNotFound)
			_, err := svc.Update(ctx, admin, target.ID, service.UpdateUserInput{Name: ptr("x")})
			Expect(err).To(MatchError(domain.ErrNotFound))
		})
	})

	Describe("Delete", func() {
		It("deletes another user", func() {
			users.EXPECT().Delete(ctx, target.ID).Return(nil)
			Expect(svc.Delete(ctx, admin, target.ID)).To(Succeed())
		})

		It("does not let an admin delete themselves", func() {
			err := svc.Delete(ctx, admin, admin.UserID)
			Expect(err).To(MatchError(domain.ErrForbidden))
		})

		It("is forbidden for staff", func() {
			Expect(svc.Delete(ctx, staff, target.ID)).To(MatchError(domain.ErrForbidden))
		})
	})

	Describe("List", func() {
		It("passes pagination through for admins", func() {
			page := domain.Page{Page: 2, Limit: 10}
			users.EXPECT().List(ctx, page).Return([]domain.User{target}, 11, nil)
			got, total, err := svc.List(ctx, admin, page)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(1))
			Expect(total).To(Equal(11))
		})

		It("is forbidden for staff", func() {
			_, _, err := svc.List(ctx, staff, domain.Page{Page: 1, Limit: 10})
			Expect(err).To(MatchError(domain.ErrForbidden))
		})
	})
})
