package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Emmanue707/go-web-starter/internal/config"
)

var csrfRE = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)

func TestLoginFlow(t *testing.T) {
	h := testHandler(t)
	u := registerUser(t, h, "user@example.test", "password123")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/notes", nil)
	req.Host = "example.test"
	for _, c := range u.cookies {
		req.AddCookie(c)
	}
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("notes after register status=%d", rec.Code)
	}
}

func TestLoginRateLimitPerIP(t *testing.T) {
	h := testHandlerWithConfig(t, func(cfg *config.Config) {
		cfg.RateLimitLoginPerMin = 30
	})
	csrf, cookies := getPage(t, h, "/login", nil)
	form := func() string {
		v := url.Values{}
		v.Set("csrf_token", csrf)
		v.Set("email", "nobody@example.test")
		v.Set("password", "wrongpassword")
		return v.Encode()
	}
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "http://example.test/login", strings.NewReader(form()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://example.test")
		req.Host = "example.test"
		req.RemoteAddr = "203.0.113.1:1234"
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d: unexpected 429", i+1)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "http://example.test/login", strings.NewReader(form()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.test")
	req.Host = "example.test"
	req.RemoteAddr = "203.0.113.1:1234"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th login POST status=%d want 429", rec.Code)
	}
	ra := rec.Header().Get("Retry-After")
	if ra == "" {
		t.Fatal("missing Retry-After on 429")
	}
}

func TestCSRFRejection(t *testing.T) {
	h := testHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=a@b.c&password=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", rec.Code)
	}
}

func TestNotesIsolation(t *testing.T) {
	h := testHandler(t)
	userA := registerUser(t, h, "a@test.local", "password123")
	userB := registerUser(t, h, "b@test.local", "password123")

	createNote(t, h, userA, "secret-a")
	idB := createNote(t, h, userB, "secret-b")

	req := httptest.NewRequest(http.MethodGet, "http://example.test/notes/"+idB, nil)
	for _, c := range userA.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("user A accessing B note: status=%d", rec.Code)
	}
}

type testUser struct {
	cookies []*http.Cookie
	csrf    string
}

func registerUser(t *testing.T, h http.Handler, email, password string) testUser {
	t.Helper()
	csrf, cookies := getPage(t, h, "/register", nil)
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("email", email)
	form.Set("password", password)
	req := httptest.NewRequest(http.MethodPost, "http://example.test/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.test")
	req.Host = "example.test"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("register %s status=%d", email, rec.Code)
	}
	cookies = mergeCookies(cookies, rec.Result().Cookies())
	return testUser{cookies: cookies}
}

func createNote(t *testing.T, h http.Handler, u testUser, title string) string {
	t.Helper()
	csrf, cookies := getPage(t, h, "/notes", u.cookies)
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("title", title)
	form.Set("body", "body")
	req := httptest.NewRequest(http.MethodPost, "http://example.test/notes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.test")
	req.Host = "example.test"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create note status=%d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	parts := strings.Split(strings.TrimPrefix(loc, "/notes/"), "/")
	return parts[0]
}

func getPage(t *testing.T, h http.Handler, path string, cookies []*http.Cookie) (csrf string, out []*http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil)
	req.Host = "example.test"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out = mergeCookies(cookies, rec.Result().Cookies())
	m := csrfRE.FindStringSubmatch(rec.Body.String())
	if len(m) < 2 {
		t.Fatalf("no csrf on %s", path)
	}
	return m[1], out
}

func mergeCookies(old, new []*http.Cookie) []*http.Cookie {
	m := map[string]*http.Cookie{}
	for _, c := range old {
		m[c.Name] = c
	}
	for _, c := range new {
		m[c.Name] = c
	}
	out := make([]*http.Cookie, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	return out
}
