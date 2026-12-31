package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/notes"
	"github.com/Emmanue707/go-web-starter/internal/pagination"
)

func (h *Handlers) notesList(w http.ResponseWriter, r *http.Request) {
	if h.notes == nil {
		h.serverError(w, r, nil)
		return
	}
	userID, ok := h.requireLogin(w, r)
	if !ok {
		return
	}
	page, perPage := pagination.ParseOffset(r)
	status := r.URL.Query().Get("status")
	list, pg, err := h.notes.ListOffset(r.Context(), userID, status, page, perPage)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	items := make([]noteView, len(list))
	for i, n := range list {
		items[i] = toNoteView(n)
	}
	data := struct {
		pageData
		Notes  []noteView
		Nav    pagination.Nav
		Status string
		Flash  string
	}{
		pageData: h.page(r, "Notes", "notes-main"),
		Notes:    items,
		Nav:      pagination.OffsetNav("/notes", pg, map[string]string{"status": status}),
		Status:   status,
		Flash:    r.URL.Query().Get("flash"),
	}
	if err := h.tmpl.Render(w, "base", data); err != nil {
		h.serverError(w, r, err)
	}
}

func (h *Handlers) notesCreate(w http.ResponseWriter, r *http.Request) {
	if h.notes == nil {
		h.serverError(w, r, nil)
		return
	}
	userID, ok := h.requireLogin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.serverError(w, r, err)
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	body := strings.TrimSpace(r.FormValue("body"))
	if title == "" || body == "" {
		http.Redirect(w, r, "/notes?flash=missing", http.StatusSeeOther)
		return
	}
	id, err := h.notes.Create(r.Context(), userID, title, body)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/notes/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *Handlers) notesShow(w http.ResponseWriter, r *http.Request) {
	if h.notes == nil {
		h.serverError(w, r, nil)
		return
	}
	userID, ok := h.requireLogin(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		h.notFound(w, r)
		return
	}
	n, err := h.notes.Get(r.Context(), userID, id)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	if n == nil {
		h.notFound(w, r)
		return
	}
	data := struct {
		pageData
		Note noteView
	}{
		pageData: h.page(r, n.Title, "note-show-main"),
		Note:     toNoteView(*n),
	}
	if err := h.tmpl.Render(w, "base", data); err != nil {
		h.serverError(w, r, err)
	}
}

func (h *Handlers) notesDelete(w http.ResponseWriter, r *http.Request) {
	if h.notes == nil {
		h.serverError(w, r, nil)
		return
	}
	userID, ok := h.requireLogin(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		h.notFound(w, r)
		return
	}
	if err := h.notes.Delete(r.Context(), userID, id); err != nil {
		h.notFound(w, r)
		return
	}
	http.Redirect(w, r, "/notes?flash=deleted", http.StatusSeeOther)
}

func (h *Handlers) demoSendEmail(w http.ResponseWriter, r *http.Request) {
	if h.jobStore == nil {
		h.serverError(w, r, nil)
		return
	}
	if _, ok := h.requireLogin(w, r); !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.serverError(w, r, err)
		return
	}
	to := strings.TrimSpace(r.FormValue("to"))
	if to == "" {
		to = UserEmail(r.Context())
	}
	_, err := h.jobStore.Enqueue(r.Context(), "default", "email.send", map[string]string{
		"to":      to,
		"subject": "Test from go-web-starter",
		"body":    "Queued at " + clock.FormatDateTime(clock.Now()),
	}, clock.Now().UTC(), 5)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/notes?flash=email_queued", http.StatusSeeOther)
}

type noteView struct {
	ID        int64
	Title     string
	Body      string
	Status    string
	CreatedAt string
	UpdatedAt string
}

func toNoteView(n notes.Note) noteView {
	return noteView{
		ID:        n.ID,
		Title:     n.Title,
		Body:      n.Body,
		Status:    n.Status,
		CreatedAt: clock.FormatDateTime(n.CreatedAt),
		UpdatedAt: clock.FormatDateTime(n.UpdatedAt),
	}
}
