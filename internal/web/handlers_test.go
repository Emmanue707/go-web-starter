package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/cache"
	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/jobs"
	"github.com/Emmanue707/go-web-starter/internal/notes"
	"github.com/Emmanue707/go-web-starter/internal/ratelimit"
	"github.com/Emmanue707/go-web-starter/internal/session"
	"github.com/Emmanue707/go-web-starter/internal/testutil"
	"github.com/Emmanue707/go-web-starter/internal/users"
)

func testHandler(t *testing.T) http.Handler {
	return testHandlerWithConfig(t, nil)
}

func testHandlerWithConfig(t *testing.T, adjust func(*config.Config)) http.Handler {
	t.Helper()
	clock.InitLocal()
	sqlDB, cfg := testutil.SQLiteMemory(t)
	mem := cache.NewMemory(50, 0)
	t.Cleanup(func() { mem.Close() })
	cfg.AppName = "test-app"
	cfg.BaseURL = "http://example.test"
	cfg.AppEnv = "test"
	if adjust != nil {
		adjust(cfg)
	}
	notesSvc := notes.NewService(sqlDB, cfg, mem)
	jobStore := jobs.NewStore(sqlDB, cfg)
	usersStore := users.NewStore(sqlDB, cfg)
	sessionStore := session.NewStore(sqlDB, cfg)
	limiter := auth.NewConcurrencyLimiter(2, 0)
	hasher := auth.NewHasher(auth.DefaultParams(19456), limiter)
	rateStore := ratelimit.NewStore(1000, 0)
	manifest, err := NewAssetManifest()
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := NewTemplates(manifest)
	if err != nil {
		t.Fatal(err)
	}
	ready := func() bool {
		return db.Ping(context.Background(), sqlDB) == nil
	}
	log := slog.New(slog.DiscardHandler)
	h := NewHandlers(cfg, tmpl, ready, notesSvc, jobStore, usersStore, sessionStore, hasher, rateStore, log)
	return h.Handler(log, manifest)
}

func TestHealthz(t *testing.T) {
	h := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); body != "ok" {
		t.Fatalf("body = %q, want ok", body)
	}
}

func TestStaticCacheHeaders(t *testing.T) {
	manifest, err := NewAssetManifest()
	if err != nil {
		t.Fatal(err)
	}
	cssURL := manifest.URL("app.css")
	h := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, cssURL, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("cache-control = %q, want immutable", cc)
	}
}

func TestHTMLNoStore(t *testing.T) {
	h := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req.Host = "example.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache-control = %q, want no-store", cc)
	}
}

func TestNotFound(t *testing.T) {
	h := testHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/missing-page", nil)
	req.Host = "example.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestNotesCreateAndShow(t *testing.T) {
	h := testHandler(t)
	u := registerUser(t, h, "notes@test.local", "password123")
	csrf, cookies := getPage(t, h, "/notes", u.cookies)
	form := url.Values{}
	form.Set("csrf_token", csrf)
	form.Set("title", "Hello")
	form.Set("body", "World")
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
		t.Fatalf("create status=%d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	req2 := httptest.NewRequest(http.MethodGet, loc, nil)
	req2.Host = "example.test"
	for _, c := range mergeCookies(cookies, rec.Result().Cookies()) {
		req2.AddCookie(c)
	}
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "Hello") {
		t.Fatalf("show failed status=%d", rec2.Code)
	}
}
