package csrf

import (
	"net/http/httptest"
	"testing"
)

func TestValidToken(t *testing.T) {
	if !Valid("abc", "abc") {
		t.Fatal("expected valid")
	}
	if Valid("abc", "abd") {
		t.Fatal("expected invalid")
	}
}

func TestOriginMatches(t *testing.T) {
	req := httptest.NewRequest("POST", "http://example.test/login", nil)
	req.Host = "example.test"
	req.Header.Set("Origin", "http://example.test")
	if !OriginMatchesHost(req) {
		t.Fatal("expected match")
	}
	req.Header.Set("Origin", "http://evil.test")
	if OriginMatchesHost(req) {
		t.Fatal("expected mismatch")
	}
}
