package pagination

import (
	"net/http"
	"net/url"
	"strconv"
)

const (
	DefaultPerPage = 20
	MaxPerPage     = 100
)

type Offset struct {
	Page       int
	PerPage    int
	Total      int64
	TotalPages int
}

func ParseOffset(r *http.Request) (page, perPage int) {
	page = parseIntDefault(r.URL.Query().Get("page"), 1)
	perPage = parseIntDefault(r.URL.Query().Get("per_page"), DefaultPerPage)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	if perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return page, perPage
}

func (o Offset) Limit() int {
	return o.PerPage
}

func (o Offset) OffsetRows() int {
	return (o.Page - 1) * o.PerPage
}

func NewOffset(page, perPage int, total int64) Offset {
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(perPage) - 1) / int64(perPage))
	}
	return Offset{
		Page:       page,
		PerPage:    perPage,
		Total:      total,
		TotalPages: totalPages,
	}
}

func (o Offset) HasPrev() bool {
	return o.Page > 1
}

func (o Offset) HasNext() bool {
	return o.TotalPages > 0 && o.Page < o.TotalPages
}

type Keyset struct {
	PerPage    int
	HasMore    bool
	NextCursor string
	PrevCursor string
}

func ParseKeyset(r *http.Request) (perPage int, cursor string) {
	perPage = parseIntDefault(r.URL.Query().Get("per_page"), DefaultPerPage)
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	if perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return perPage, r.URL.Query().Get("cursor")
}

func parseIntDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

type Nav struct {
	BasePath   string
	Page       int
	PerPage    int
	TotalPages int
	HasPrev    bool
	HasNext    bool
	PrevPage   int
	NextPage   int
	QueryExtra map[string]string
}

func OffsetNav(base string, o Offset, extra map[string]string) Nav {
	nav := Nav{
		BasePath:   base,
		Page:       o.Page,
		PerPage:    o.PerPage,
		TotalPages: o.TotalPages,
		HasPrev:    o.HasPrev(),
		HasNext:    o.HasNext(),
		QueryExtra: extra,
	}
	if nav.HasPrev {
		nav.PrevPage = o.Page - 1
	}
	if nav.HasNext {
		nav.NextPage = o.Page + 1
	}
	return nav
}

func (n Nav) PageURL(page int) string {
	q := url.Values{}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if n.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(n.PerPage))
	}
	for k, v := range n.QueryExtra {
		if v != "" {
			q.Set(k, v)
		}
	}
	if qs := q.Encode(); qs != "" {
		return n.BasePath + "?" + qs
	}
	return n.BasePath
}

func (n Nav) PrevURL() string {
	if !n.HasPrev {
		return ""
	}
	return n.PageURL(n.PrevPage)
}

func (n Nav) NextURL() string {
	if !n.HasNext {
		return ""
	}
	return n.PageURL(n.NextPage)
}
