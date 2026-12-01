package auth_test

import (
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/uzairali245/inventory-management-system/backend/internal/auth"
	"github.com/uzairali245/inventory-management-system/backend/internal/domain"
)

const secret = "test-secret-that-is-at-least-32-bytes-long"

var _ = Describe("TokenManager", func() {
	var (
		tm     *auth.TokenManager
		userID uuid.UUID
		now    time.Time
	)

	BeforeEach(func() {
		var err error
		tm, err = auth.NewTokenManager(secret, 15*time.Minute)
		Expect(err).NotTo(HaveOccurred())
		userID = uuid.New()
		now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		tm = tm.WithClock(func() time.Time { return now })
	})

	It("rejects secrets shorter than 32 bytes", func() {
		_, err := auth.NewTokenManager("too-short", time.Minute)
		Expect(err).To(HaveOccurred())
	})

	It("round-trips the user id and role", func() {
		tok, exp, err := tm.Issue(userID, domain.RoleAdmin)
		Expect(err).NotTo(HaveOccurred())
		Expect(exp).To(Equal(now.Add(15 * time.Minute)))

		p, err := tm.Verify(tok)
		Expect(err).NotTo(HaveOccurred())
		Expect(p).To(Equal(domain.Principal{UserID: userID, Role: domain.RoleAdmin}))
	})

	It("rejects an expired token", func() {
		tok, _, _ := tm.Issue(userID, domain.RoleStaff)
		later := tm.WithClock(func() time.Time { return now.Add(16 * time.Minute) })
		_, err := later.Verify(tok)
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})

	It("rejects a token signed with another secret", func() {
		other, _ := auth.NewTokenManager(strings.Repeat("x", 40), time.Minute)
		tok, _, _ := other.WithClock(func() time.Time { return now }).Issue(userID, domain.RoleAdmin)
		_, err := tm.Verify(tok)
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})

	It("rejects a tampered payload (e.g. role escalated to admin)", func() {
		tok, _, _ := tm.Issue(userID, domain.RoleStaff)
		forged, _, _ := tm.Issue(userID, domain.RoleAdmin)
		parts, forgedParts := strings.Split(tok, "."), strings.Split(forged, ".")
		tampered := parts[0] + "." + forgedParts[1] + "." + parts[2] // admin payload, staff signature
		_, err := tm.Verify(tampered)
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})

	It(`rejects unsigned tokens (alg "none")`, func() {
		claims := jwt.MapClaims{
			"sub": userID.String(), "role": "admin", "iss": "ims-api", "aud": "ims",
			"exp": now.Add(time.Hour).Unix(),
		}
		tok, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
		Expect(err).NotTo(HaveOccurred())
		_, err = tm.Verify(tok)
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})

	It("rejects tokens with an unknown role", func() {
		claims := jwt.MapClaims{
			"sub": userID.String(), "role": "superuser", "iss": "ims-api", "aud": "ims",
			"exp": now.Add(time.Hour).Unix(),
		}
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		_, err := tm.Verify(tok)
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})

	It("rejects garbage", func() {
		_, err := tm.Verify("not.a.jwt")
		Expect(err).To(MatchError(auth.ErrInvalidToken))
	})
})

var _ = Describe("Passwords", func() {
	It("hashes with bcrypt and verifies", func() {
		h, err := auth.HashPassword("Correct-Horse-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(h).To(HavePrefix("$2a$12$"))
		Expect(auth.CheckPassword(h, "Correct-Horse-1")).To(BeTrue())
		Expect(auth.CheckPassword(h, "wrong")).To(BeFalse())
	})
})

var _ = Describe("Refresh tokens", func() {
	It("are random, URL-safe, and stored only as a SHA-256 hash", func() {
		t1, h1, err := auth.NewRefreshToken()
		Expect(err).NotTo(HaveOccurred())
		t2, _, _ := auth.NewRefreshToken()

		Expect(t1).NotTo(Equal(t2))
		Expect(t1).To(MatchRegexp(`^[A-Za-z0-9_-]{43}$`))
		Expect(h1).To(HaveLen(64))
		Expect(h1).NotTo(ContainSubstring(t1))
		Expect(auth.HashRefreshToken(t1)).To(Equal(h1))
	})
})
