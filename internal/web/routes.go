package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/httpserver"
	"github.com/Emmanue707/go-web-starter/internal/ratelimit"
)

func (h *Handlers) Handler(log *slog.Logger, manifest *AssetManifest) http.Handler {
	mux := http.NewServeMux()
	staticFiles := manifest.HashedFiles()

	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		serveHashedStatic(w, r, staticFiles)
	})
	mux.HandleFunc("GET /{$}", h.home)
	mux.HandleFunc("GET /login", h.loginShow)
	mux.HandleFunc("POST /login", h.loginSubmit)
	mux.HandleFunc("GET /register", h.registerShow)
	mux.HandleFunc("POST /register", h.registerSubmit)
	mux.HandleFunc("POST /logout", h.logout)
	mux.HandleFunc("GET /notes", h.notesList)
	mux.HandleFunc("POST /notes", h.notesCreate)
	mux.HandleFunc("GET /notes/{id}", h.notesShow)
	mux.HandleFunc("POST /notes/{id}/delete", h.notesDelete)
	mux.HandleFunc("POST /demo/send-email", h.demoSendEmail)
	mux.HandleFunc("GET /{path...}", func(w http.ResponseWriter, r *http.Request) {
		h.notFound(w, r)
	})

	limits := ratelimit.LimitsFromConfig(h.cfg)
	var handler http.Handler = mux
	handler = h.rateLimitWriteMiddleware(limits, handler)
	handler = h.csrfMiddleware(handler)
	handler = h.sessionMiddleware(handler)
	handler = h.rateLimitAuthMiddleware(limits, handler)
	handler = SecurityHeaders(h.cfg, handler)
	handler = httpserver.AccessLog(log)(handler)
	handler = httpserver.Recover(log)(handler)
	handler = httpserver.RequestID(handler)
	return handler
}

func serveHashedStatic(w http.ResponseWriter, r *http.Request, files map[string][]byte) {
	name := strings.TrimPrefix(r.URL.Path, "/static/")
	if name == "" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	data, ok := files[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	switch {
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
