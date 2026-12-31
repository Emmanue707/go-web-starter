package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/Emmanue707/go-web-starter/internal/session"
	"github.com/Emmanue707/go-web-starter/internal/users"
)

func (h *Handlers) loginShow(w http.ResponseWriter, r *http.Request) {
	if UserID(r.Context()) != 0 {
		http.Redirect(w, r, "/notes", http.StatusSeeOther)
		return
	}
	data := struct {
		pageData
		Next  string
		Error string
	}{
		pageData: h.page(r, "Log in", "login-main"),
		Next:     r.URL.Query().Get("next"),
		Error:    r.URL.Query().Get("error"),
	}
	_ = h.tmpl.Render(w, "base", data)
}

func (h *Handlers) loginSubmit(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	next := safeNext(r.FormValue("next"))
	user, err := h.users.ByEmail(r.Context(), email)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	if user == nil {
		http.Redirect(w, r, "/login?error=invalid&next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	ok, err := h.hasher.Verify(r.Context(), password, user.PasswordHash)
	if h.respondBusy(w, err) {
		return
	}
	if err != nil || !ok {
		http.Redirect(w, r, "/login?error=invalid&next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	token := SessionToken(r.Context())
	newTok, _, err := h.sessions.Rotate(r.Context(), token, user.ID)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	session.WriteCookie(w, h.sessions.CookieConfig(), newTok)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (h *Handlers) registerShow(w http.ResponseWriter, r *http.Request) {
	if UserID(r.Context()) != 0 {
		http.Redirect(w, r, "/notes", http.StatusSeeOther)
		return
	}
	data := struct {
		pageData
		Error string
	}{
		pageData: h.page(r, "Register", "register-main"),
		Error:    r.URL.Query().Get("error"),
	}
	_ = h.tmpl.Render(w, "base", data)
}

func (h *Handlers) registerSubmit(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	if email == "" || len(password) < 8 {
		http.Redirect(w, r, "/register?error=invalid", http.StatusSeeOther)
		return
	}
	hash, err := h.hasher.Hash(r.Context(), password)
	if h.respondBusy(w, err) {
		return
	}
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	_, err = h.users.Create(r.Context(), email, hash)
	if err == users.ErrEmailTaken {
		http.Redirect(w, r, "/register?error=taken", http.StatusSeeOther)
		return
	}
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	user, err := h.users.ByEmail(r.Context(), email)
	if err != nil || user == nil {
		h.serverError(w, r, err)
		return
	}
	token := SessionToken(r.Context())
	newTok, _, err := h.sessions.Rotate(r.Context(), token, user.ID)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	session.WriteCookie(w, h.sessions.CookieConfig(), newTok)
	http.Redirect(w, r, "/notes", http.StatusSeeOther)
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	token := SessionToken(r.Context())
	_ = h.sessions.DeleteToken(r.Context(), token)
	session.ClearCookie(w, h.sessions.CookieConfig())
	newTok, _, err := h.sessions.Create(r.Context(), nil)
	if err == nil {
		session.WriteCookie(w, h.sessions.CookieConfig(), newTok)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/notes"
	}
	return next
}
