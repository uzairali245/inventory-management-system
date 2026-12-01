package apitest_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type apiResp struct {
	Status int
	Body   map[string]any
}

func call(c *http.Client, method, path, token string, body any) apiResp {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, server.URL+path, rdr)
	Expect(err).NotTo(HaveOccurred())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = res.Body.Close() }()
	out := apiResp{Status: res.StatusCode}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		Expect(json.Unmarshal(raw, &out.Body)).To(Succeed(), string(raw))
	}
	return out
}

func data(r apiResp) map[string]any { return r.Body["data"].(map[string]any) }

func login(c *http.Client, email, password string) string {
	r := call(c, "POST", "/api/v1/sessions", "", map[string]string{"email": email, "password": password})
	Expect(r.Status).To(Equal(http.StatusCreated), "%v", r.Body)
	return data(r)["access_token"].(string)
}

func refreshCookieValue(c *http.Client) string {
	req, _ := http.NewRequest("POST", server.URL+"/api/v1/sessions/refresh", nil)
	for _, ck := range c.Jar.Cookies(req.URL) {
		if ck.Name == "ims_refresh" {
			return ck.Value
		}
	}
	return ""
}

var _ = Describe("Auth flow (end to end)", Ordered, Label("integration"), func() {
	BeforeAll(func(ctx SpecContext) {
		Expect(tdb.Truncate(ctx)).To(Succeed())
		Expect(tdb.Seed(ctx)).To(Succeed()) // admin@example.com / Admin123!, staff@example.com / Staff123!
	})

	It("logs in, uses the access token, refreshes, and detects refresh-token replay", func() {
		browser := newClient()
		access := login(browser, "staff@example.com", "Staff123!")

		me := call(browser, "GET", "/api/v1/users/me", access, nil)
		Expect(me.Status).To(Equal(http.StatusOK))
		Expect(data(me)["email"]).To(Equal("staff@example.com"))
		Expect(data(me)).NotTo(HaveKey("password_hash"))

		firstRefresh := refreshCookieValue(browser)
		Expect(firstRefresh).NotTo(BeEmpty())

		// Refresh: new access token + rotated cookie.
		r := call(browser, "POST", "/api/v1/sessions/refresh", "", nil)
		Expect(r.Status).To(Equal(http.StatusOK))
		Expect(data(r)["access_token"]).NotTo(BeEmpty())
		Expect(refreshCookieValue(browser)).NotTo(Equal(firstRefresh))

		// An attacker replays the first (already rotated) refresh token...
		attacker := newClient()
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/sessions/refresh", nil)
		req.AddCookie(&http.Cookie{Name: "ims_refresh", Value: firstRefresh})
		res, err := attacker.Do(req)
		Expect(err).NotTo(HaveOccurred())
		_ = res.Body.Close()
		Expect(res.StatusCode).To(Equal(http.StatusUnauthorized))

		// ...which revokes the legitimate session too.
		r = call(browser, "POST", "/api/v1/sessions/refresh", "", nil)
		Expect(r.Status).To(Equal(http.StatusUnauthorized))
		Expect(r.Body["error"].(map[string]any)["code"]).To(Equal("refresh_token_reused"))
	})

	It("logs out: the refresh token stops working", func() {
		browser := newClient()
		login(browser, "staff@example.com", "Staff123!")
		token := refreshCookieValue(browser)

		Expect(call(browser, "DELETE", "/api/v1/sessions/current", "", nil).Status).To(Equal(http.StatusNoContent))
		Expect(refreshCookieValue(browser)).To(BeEmpty())

		replay := newClient()
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/sessions/refresh", nil)
		req.AddCookie(&http.Cookie{Name: "ims_refresh", Value: token})
		res, _ := replay.Do(req)
		_ = res.Body.Close()
		Expect(res.StatusCode).To(Equal(http.StatusUnauthorized))
	})

	It("rejects a wrong password and an unknown email identically", func() {
		c := newClient()
		wrong := call(c, "POST", "/api/v1/sessions", "", map[string]string{"email": "staff@example.com", "password": "nope"})
		unknown := call(c, "POST", "/api/v1/sessions", "", map[string]string{"email": "ghost@example.com", "password": "nope"})
		Expect(wrong.Status).To(Equal(http.StatusUnauthorized))
		Expect(unknown).To(Equal(wrong))
	})

	It("lets an admin manage users, and enforces roles", func() {
		adminC := newClient()
		admin := login(adminC, "ADMIN@example.com", "Admin123!") // email is case-insensitive

		created := call(adminC, "POST", "/api/v1/users", admin, map[string]string{
			"email": "new.staff@example.com", "name": "New Staff", "password": "Password-123",
		})
		Expect(created.Status).To(Equal(http.StatusCreated))
		newID := data(created)["id"].(string)
		Expect(data(created)["role"]).To(Equal("staff"))

		dup := call(adminC, "POST", "/api/v1/users", admin, map[string]string{
			"email": "NEW.STAFF@example.com", "name": "Dup", "password": "Password-123",
		})
		Expect(dup.Status).To(Equal(http.StatusConflict))

		// The new user can log in, but cannot manage users.
		staffC := newClient()
		staff := login(staffC, "new.staff@example.com", "Password-123")
		Expect(call(staffC, "GET", "/api/v1/users", staff, nil).Status).To(Equal(http.StatusForbidden))

		// Admin changes their password: their sessions end.
		Expect(call(adminC, "PATCH", "/api/v1/users/"+newID, admin, map[string]string{"password": "Another-Pass-9"}).Status).
			To(Equal(http.StatusOK))
		Expect(call(staffC, "POST", "/api/v1/sessions/refresh", "", nil).Status).To(Equal(http.StatusUnauthorized))
		login(newClient(), "new.staff@example.com", "Another-Pass-9")

		list := call(adminC, "GET", "/api/v1/users?limit=2", admin, nil)
		Expect(list.Status).To(Equal(http.StatusOK))
		Expect(list.Body["data"]).To(HaveLen(2))
		Expect(list.Body["meta"]).To(HaveKeyWithValue("total", BeNumerically("==", 3)))

		Expect(call(adminC, "DELETE", "/api/v1/users/"+newID, admin, nil).Status).To(Equal(http.StatusNoContent))
		Expect(call(adminC, "GET", "/api/v1/users/"+newID, admin, nil).Status).To(Equal(http.StatusNotFound))
	})
})
