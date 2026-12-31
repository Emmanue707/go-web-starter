package web

import (
	"log/slog"
	"net/http"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/jobs"
	"github.com/Emmanue707/go-web-starter/internal/notes"
	"github.com/Emmanue707/go-web-starter/internal/ratelimit"
	"github.com/Emmanue707/go-web-starter/internal/session"
	"github.com/Emmanue707/go-web-starter/internal/users"
)

type Handlers struct {
	cfg       *config.Config
	tmpl      *TemplateSet
	ready     func() bool
	notes     *notes.Service
	jobStore  *jobs.Store
	users     *users.Store
	sessions  *session.Store
	hasher    *auth.Hasher
	rateLimit *ratelimit.Store
	log       *slog.Logger
}

func NewHandlers(cfg *config.Config, tmpl *TemplateSet, ready func() bool, notesSvc *notes.Service, jobStore *jobs.Store, usersStore *users.Store, sessions *session.Store, hasher *auth.Hasher, rl *ratelimit.Store, log *slog.Logger) *Handlers {
	return &Handlers{
		cfg: cfg, tmpl: tmpl, ready: ready, notes: notesSvc, jobStore: jobStore,
		users: usersStore, sessions: sessions, hasher: hasher, rateLimit: rl, log: log,
	}
}

type pageData struct {
	Title       string
	AppName     string
	BaseURL     string
	Year        string
	MainPartial string
	CSRFToken   string
	UserEmail   string
	LoggedIn    bool
}

func (h *Handlers) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		h.notFound(w, r)
		return
	}
	data := h.page(r, "Home", "home-main")
	if err := h.tmpl.Render(w, "base", data); err != nil {
		h.serverError(w, r, err)
	}
}

func (h *Handlers) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (h *Handlers) readyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.ready != nil && !h.ready() {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("not ready"))
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ready"))
}

func (h *Handlers) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNotFound)
	data := h.page(r, "Page not found", "404-main")
	_ = h.tmpl.Render(w, "base", data)
}

func (h *Handlers) serverError(w http.ResponseWriter, r *http.Request, _ error) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusInternalServerError)
	data := h.page(r, "Something went wrong", "500-main")
	_ = h.tmpl.Render(w, "base", data)
}

func (h *Handlers) page(r *http.Request, title, mainPartial string) pageData {
	email := UserEmail(r.Context())
	return pageData{
		Title:       title,
		AppName:     h.cfg.AppName,
		BaseURL:     h.cfg.BaseURL,
		Year:        clockYear(),
		MainPartial: mainPartial,
		CSRFToken:   CSRFToken(r.Context()),
		UserEmail:   email,
		LoggedIn:    UserID(r.Context()) != 0,
	}
}
