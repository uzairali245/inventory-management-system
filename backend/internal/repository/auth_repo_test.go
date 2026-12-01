package repository_test

import (
	"sync"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
	"github.com/uzairali245/inventory-management-system/backend/internal/repository"
)

var _ = Describe("User & session repositories", Ordered, Label("integration"), func() {
	var (
		users    *repository.UserRepo
		sessions *repository.SessionRepo
		alice    domain.User
	)

	BeforeAll(func() {
		migrateUp()
		users = repository.NewUserRepo(pool)
		sessions = repository.NewSessionRepo(pool)
	})

	BeforeEach(func(ctx SpecContext) {
		truncateAll(ctx)
		var err error
		alice, err = users.Create(ctx, domain.User{
			Email: "alice@example.com", PasswordHash: "hash", Name: "Alice", Role: domain.RoleStaff,
		})
		Expect(err).NotTo(HaveOccurred())
	})

	Describe("UserRepo", func() {
		It("maps a duplicate email (any case) to an email_taken conflict", func(ctx SpecContext) {
			_, err := users.Create(ctx, domain.User{Email: "ALICE@example.com", PasswordHash: "h", Name: "A2", Role: domain.RoleStaff})
			Expect(err).To(MatchError(domain.ErrConflict))
			var cerr *domain.ConflictError
			Expect(err).To(BeAssignableToTypeOf(cerr))
			Expect(err.(*domain.ConflictError).Code).To(Equal("email_taken"))
		})

		It("maps missing rows to ErrNotFound", func(ctx SpecContext) {
			_, err := users.GetByID(ctx, uuid.New())
			Expect(err).To(MatchError(domain.ErrNotFound))
			_, err = users.Update(ctx, uuid.New(), repository.UserUpdate{})
			Expect(err).To(MatchError(domain.ErrNotFound))
			Expect(users.Delete(ctx, uuid.New())).To(MatchError(domain.ErrNotFound))
		})

		It("applies partial updates", func(ctx SpecContext) {
			role := domain.RoleAdmin
			u, err := users.Update(ctx, alice.ID, repository.UserUpdate{Role: &role})
			Expect(err).NotTo(HaveOccurred())
			Expect(u.Role).To(Equal(domain.RoleAdmin))
			Expect(u.Name).To(Equal("Alice"))
		})

		It("lists with a total count", func(ctx SpecContext) {
			_, _ = users.Create(ctx, domain.User{Email: "bob@example.com", PasswordHash: "h", Name: "Bob", Role: domain.RoleStaff})
			page, total, err := users.List(ctx, domain.Page{Page: 1, Limit: 1})
			Expect(err).NotTo(HaveOccurred())
			Expect(page).To(HaveLen(1))
			Expect(total).To(Equal(2))
		})
	})

	Describe("SessionRepo.Rotate", func() {
		week := func() time.Time { return time.Now().Add(7 * 24 * time.Hour) }

		BeforeEach(func(ctx SpecContext) {
			Expect(sessions.Create(ctx, alice.ID, "hash-1", week())).To(Succeed())
		})

		It("swaps the old token for a new one and returns the user", func(ctx SpecContext) {
			u, err := sessions.Rotate(ctx, "hash-1", "hash-2", week())
			Expect(err).NotTo(HaveOccurred())
			Expect(u.ID).To(Equal(alice.ID))

			// The new token works...
			_, err = sessions.Rotate(ctx, "hash-2", "hash-3", week())
			Expect(err).NotTo(HaveOccurred())
		})

		It("treats reuse of a rotated token as theft and revokes every session", func(ctx SpecContext) {
			Expect(sessions.Create(ctx, alice.ID, "other-device", week())).To(Succeed())
			_, err := sessions.Rotate(ctx, "hash-1", "hash-2", week())
			Expect(err).NotTo(HaveOccurred())

			_, err = sessions.Rotate(ctx, "hash-1", "attacker", week()) // replay
			Expect(err).To(MatchError(domain.ErrRefreshTokenReused))

			// The legitimate new token and the other device are both dead now.
			_, err = sessions.Rotate(ctx, "hash-2", "x", week())
			Expect(err).To(MatchError(domain.ErrRefreshTokenReused))
			_, err = sessions.Rotate(ctx, "other-device", "y", week())
			Expect(err).To(MatchError(domain.ErrRefreshTokenReused))
		})

		It("rejects unknown and expired tokens", func(ctx SpecContext) {
			_, err := sessions.Rotate(ctx, "never-issued", "x", week())
			Expect(err).To(MatchError(domain.ErrUnauthenticated))

			Expect(sessions.Create(ctx, alice.ID, "expired", time.Now().Add(-time.Minute))).To(Succeed())
			_, err = sessions.Rotate(ctx, "expired", "y", week())
			Expect(err).To(MatchError(domain.ErrUnauthenticated))
		})

		It("rejects tokens revoked by logout", func(ctx SpecContext) {
			Expect(sessions.Revoke(ctx, "hash-1")).To(Succeed())
			Expect(sessions.Revoke(ctx, "hash-1")).To(Succeed()) // idempotent
			_, err := sessions.Rotate(ctx, "hash-1", "x", week())
			Expect(err).To(HaveOccurred())
		})

		It("lets exactly one of two concurrent refreshes win", func(ctx SpecContext) {
			var (
				wg   sync.WaitGroup
				mu   sync.Mutex
				errs []error
			)
			for i := range 2 {
				wg.Add(1)
				go func() {
					defer GinkgoRecover()
					defer wg.Done()
					_, err := sessions.Rotate(ctx, "hash-1", "next-"+string(rune('a'+i)), week())
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}()
			}
			wg.Wait()
			Expect(errs).To(ConsistOf(BeNil(), MatchError(domain.ErrRefreshTokenReused)))
		})

		It("deletes a user's sessions with the user", func(ctx SpecContext) {
			Expect(users.Delete(ctx, alice.ID)).To(Succeed())
			_, err := sessions.Rotate(ctx, "hash-1", "x", week())
			Expect(err).To(MatchError(domain.ErrUnauthenticated))
		})
	})
})
