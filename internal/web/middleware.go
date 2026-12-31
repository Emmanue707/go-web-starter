package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/csrf"
	"github.com/Emmanue707/go-web-starter/internal/ratelimit"
	"github.com/Emmanue707/go-web-starter/internal/session"
)

func (h *Handlers) sessionMiddleware(next http.Handler) http.Handler {
	cfg := h.sessions.CookieConfig()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		token := session.ReadCookie(r, cfg.Name)
		var rec *session.Record
		var csrfTok string
		var err error
		if token != "" {
			rec, csrfTok, err = h.sessions.Lookup(r.Context(), token)
			if err != nil && h.log != nil {
				h.log.Error("session lookup", "error", err)
			}
		}
		if rec == nil {
			token, csrfTok, err = h.sessions.Create(r.Context(), nil)
			if err != nil {
				h.serverError(w, r, err)
				return
			}
			session.WriteCookie(w, cfg, token)
			rec = &session.Record{}
		}
		var userID int64
		var email string
		if rec.UserID.Valid {
			userID = rec.UserID.Int64
			if u, err := h.users.ByID(r.Context(), userID); err == nil && u != nil {
				email = u.Email
			}
		}
		ctx := WithSession(r.Context(), token, csrfTok, userID, email)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handlers) csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if csrf.SafeMethod(r.Method) || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		if !csrf.OriginMatchesHost(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		expected := CSRFToken(r.Context())
		provided := csrf.TokenFromRequest(r)
		if !csrf.Valid(expected, provided) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) rateLimitAuthMiddleware(limits ratelimit.Limits, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ratelimit.ClientIP(r, h.cfg.TrustedProxyCIDRs)
		if r.Method == http.MethodPost && r.URL.Path == "/login" {
			if !h.allowRate("login:"+ip, limits.LoginPerMin, 5, w) {
				return
			}
		}
		if r.Method == http.MethodPost && r.URL.Path == "/register" {
			if !h.allowRate("register:"+ip, limits.RegisterPerMin, 5, w) {
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) rateLimitWriteMiddleware(limits ratelimit.Limits, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ratelimit.ClientIP(r, h.cfg.TrustedProxyCIDRs)
		if !csrf.SafeMethod(r.Method) && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			if !h.allowRate("ip:"+ip+":"+r.Method, limits.WritePerSec, limits.WriteBurst, w) {
				return
			}
			if uid := UserID(r.Context()); uid > 0 {
				if !h.allowRate("user:"+strconv.FormatInt(uid, 10), limits.WritePerSec, limits.WriteBurst, w) {
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) allowRate(key string, rate, burst float64, w http.ResponseWriter) bool {
	ok, retry := h.rateLimit.Allow(key, rate, burst)
	if ok {
		return true
	}
	sec := int(retry.Round(time.Second).Seconds())
	if sec < 1 {
		sec = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(sec))
	http.Error(w, "too many requests", http.StatusTooManyRequests)
	return false
}

func SecurityHeaders(cfg *config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		w.Header().Set("X-Frame-Options", "DENY")
		if cfg.AppEnv == "production" && strings.HasPrefix(cfg.BaseURL, "https://") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) respondBusy(w http.ResponseWriter, err error) bool {
	if errors.Is(err, auth.ErrBusy) {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "password hashing busy, try again", http.StatusServiceUnavailable)
		return true
	}
	return false
}

func (h *Handlers) requireLogin(w http.ResponseWriter, r *http.Request) (int64, bool) {
	uid := UserID(r.Context())
	if uid == 0 {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return 0, false
	}
	return uid, true
}
