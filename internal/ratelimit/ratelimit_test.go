package ratelimit

import (
	"net"
	"net/http/httptest"
	"testing"
)

func TestRateLimit429(t *testing.T) {
	s := NewStore(100, 0)
	rate := 1.0 / 60.0
	burst := 1.0
	key := "k"
	if ok, _ := s.Allow(key, rate, burst); !ok {
		t.Fatal("first should pass")
	}
	if ok, retry := s.Allow(key, rate, burst); ok || retry <= 0 {
		t.Fatalf("second ok=%v retry=%v", ok, retry)
	}
}

func TestClientIPTrustedProxy(t *testing.T) {
	_, n, err := net.ParseCIDR("127.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	ip := ClientIP(req, []*net.IPNet{n})
	if ip != "203.0.113.5" {
		t.Fatalf("ip=%s", ip)
	}
}
