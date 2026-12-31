package pagination

import (
	"net/http/httptest"
	"testing"
)

func TestNewOffsetPages(t *testing.T) {
	o := NewOffset(2, 20, 45)
	if o.TotalPages != 3 || !o.HasPrev() || !o.HasNext() {
		t.Fatalf("unexpected offset %+v", o)
	}
	nav := OffsetNav("/notes", o, nil)
	if nav.PrevURL() == "" || nav.NextURL() == "" {
		t.Fatal("expected nav urls")
	}
}

func TestParsePerPageCap(t *testing.T) {
	req := httptest.NewRequest("GET", "/notes?per_page=200", nil)
	_, per := ParseOffset(req)
	if per != MaxPerPage {
		t.Fatalf("per=%d", per)
	}
}
