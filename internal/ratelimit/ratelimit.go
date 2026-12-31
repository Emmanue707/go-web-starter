package ratelimit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/config"
)

type Store struct {
	mu      sync.Mutex
	keys    map[string]*bucket
	maxKeys int
	ttl     time.Duration
}

type bucket struct {
	tokens   float64
	rate     float64
	burst    float64
	last     time.Time
	lastSeen time.Time
}

func NewStore(maxKeys int, ttl time.Duration) *Store {
	if maxKeys < 1 {
		maxKeys = 10000
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &Store{keys: make(map[string]*bucket), maxKeys: maxKeys, ttl: ttl}
}

func (s *Store) Allow(key string, ratePerSec float64, burst float64) (bool, time.Duration) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evict(now)
	b, ok := s.keys[key]
	if !ok {
		b = &bucket{tokens: burst, rate: ratePerSec, burst: burst, last: now, lastSeen: now}
		s.keys[key] = b
	}
	b.lastSeen = now
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	b.tokens += elapsed * b.rate
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
	if b.tokens < 1 {
		retry := time.Duration((1 - b.tokens) / b.rate * float64(time.Second))
		if retry < time.Second {
			retry = time.Second
		}
		return false, retry
	}
	b.tokens--
	return true, 0
}

func (s *Store) evict(now time.Time) {
	if len(s.keys) <= s.maxKeys {
		return
	}
	cutoff := now.Add(-s.ttl)
	for k, b := range s.keys {
		if b.lastSeen.Before(cutoff) {
			delete(s.keys, k)
		}
	}
	if len(s.keys) > s.maxKeys {
		for k := range s.keys {
			delete(s.keys, k)
			if len(s.keys) <= s.maxKeys*8/10 {
				break
			}
		}
	}
}

func ClientIP(r *http.Request, trusted []*net.IPNet) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil && trustedProxy(ip, trusted) {
		if cf := r.Header.Get("CF-Connecting-IP"); cf != "" {
			if pip := net.ParseIP(cf); pip != nil {
				return pip.String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first := xff
			if i := strings.Index(xff, ","); i >= 0 {
				first = xff[:i]
			}
			first = strings.TrimSpace(first)
			if pip := net.ParseIP(first); pip != nil {
				return pip.String()
			}
		}
	}
	if ip != nil {
		return ip.String()
	}
	return host
}

func trustedProxy(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

type Limits struct {
	LoginPerMin    float64
	RegisterPerMin float64
	WritePerSec    float64
	WriteBurst     float64
}

func LimitsFromConfig(cfg *config.Config) Limits {
	login := float64(cfg.RateLimitLoginPerMin) / 60.0
	if login <= 0 {
		login = 5.0 / 60.0
	}
	reg := float64(cfg.RateLimitRegisterPerMin) / 60.0
	if reg <= 0 {
		reg = 5.0 / 60.0
	}
	write := cfg.RateLimitRPS
	if write <= 0 {
		write = 10
	}
	burst := float64(cfg.RateLimitBurst)
	if burst <= 0 {
		burst = 20
	}
	return Limits{
		LoginPerMin:    login,
		RegisterPerMin: reg,
		WritePerSec:    write,
		WriteBurst:     burst,
	}
}
