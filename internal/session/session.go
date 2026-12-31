package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
)

const CookieName = "sid"

type Record struct {
	ID         int64
	UserID     sql.NullInt64
	CSRFToken  []byte
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

type Store struct {
	db           *sql.DB
	driver       string
	absoluteTTL  time.Duration
	sliding      bool
	cookieSecure bool
	cookieMaxAge int
}

func NewStore(db *sql.DB, cfg *config.Config) *Store {
	ttl := cfg.SessionAbsoluteTTL
	if ttl <= 0 {
		ttl = 14 * 24 * time.Hour
	}
	maxAge := int(ttl.Seconds())
	if maxAge < 1 {
		maxAge = 86400 * 14
	}
	return &Store{
		db:           db,
		driver:       cfg.DBDriver,
		absoluteTTL:  ttl,
		sliding:      cfg.SessionSliding,
		cookieSecure: cookieSecure(cfg),
		cookieMaxAge: maxAge,
	}
}

func cookieSecure(cfg *config.Config) bool {
	if cfg.AppEnv == "production" {
		return true
	}
	return strings.HasPrefix(cfg.BaseURL, "https://")
}

type CookieConfig struct {
	Name   string
	Secure bool
	MaxAge int
}

func (s *Store) CookieConfig() CookieConfig {
	return CookieConfig{
		Name:   CookieName,
		Secure: s.cookieSecure,
		MaxAge: s.cookieMaxAge,
	}
}

func (s *Store) Create(ctx context.Context, userID *int64) (rawToken string, csrf string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	csrfRaw := make([]byte, 32)
	if _, err := rand.Read(csrfRaw); err != nil {
		return "", "", err
	}
	now := clock.Now().UTC()
	exp := now.Add(s.absoluteTTL)
	hash := hashToken(raw)
	var uid any
	if userID != nil {
		uid = *userID
	}
	switch s.driver {
	case "sqlite":
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO sessions (token_hash, user_id, csrf_token, created_at, expires_at, last_seen_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			hash[:], uid, csrfRaw, formatTS(s.driver, now), formatTS(s.driver, exp), formatTS(s.driver, now))
	default:
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO sessions (token_hash, user_id, csrf_token, created_at, expires_at, last_seen_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			hash[:], uid, csrfRaw, now, exp, now)
	}
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(csrfRaw), nil
}

func (s *Store) Lookup(ctx context.Context, rawToken string) (*Record, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(rawToken)
	if err != nil || len(raw) == 0 {
		return nil, "", nil
	}
	hash := hashToken(raw)
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, csrf_token, expires_at, last_seen_at FROM sessions WHERE token_hash = ?`, hash[:])
	rec, csrf, err := scanRecord(s.driver, row)
	if err != nil || rec == nil {
		return nil, "", err
	}
	now := clock.Now().UTC()
	if now.After(rec.ExpiresAt) {
		_ = s.DeleteToken(ctx, rawToken)
		return nil, "", nil
	}
	exp := rec.ExpiresAt
	if s.sliding {
		exp = now.Add(s.absoluteTTL)
	}
	_ = s.touch(ctx, rec.ID, now, exp)
	rec.LastSeenAt = now
	rec.ExpiresAt = exp
	return rec, csrf, nil
}

func (s *Store) Rotate(ctx context.Context, rawToken string, userID int64) (newToken, csrf string, err error) {
	_ = s.DeleteToken(ctx, rawToken)
	return s.Create(ctx, &userID)
}

func (s *Store) DeleteToken(ctx context.Context, rawToken string) error {
	raw, err := base64.RawURLEncoding.DecodeString(rawToken)
	if err != nil {
		return nil
	}
	hash := hashToken(raw)
	_, err = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash[:])
	return err
}

func (s *Store) CleanupExpired(ctx context.Context) (int64, error) {
	now := clock.Now().UTC()
	var res sql.Result
	var err error
	switch s.driver {
	case "sqlite":
		res, err = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, formatTS(s.driver, now))
	default:
		res, err = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now)
	}
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) touch(ctx context.Context, id int64, seen, expires time.Time) error {
	switch s.driver {
	case "sqlite":
		_, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
			formatTS(s.driver, seen), formatTS(s.driver, expires), id)
		return err
	default:
		_, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
			seen, expires, id)
		return err
	}
}

func hashToken(raw []byte) [32]byte {
	return sha256.Sum256(raw)
}

func formatTS(driver string, t time.Time) string {
	if driver == "sqlite" {
		return t.UTC().Format(time.RFC3339Nano)
	}
	return t.UTC().Format("2006-01-02 15:04:05.999999")
}

func scanRecord(driver string, row *sql.Row) (*Record, string, error) {
	var rec Record
	var csrf []byte
	if driver == "sqlite" {
		var exp, seen string
		err := row.Scan(&rec.ID, &rec.UserID, &csrf, &exp, &seen)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
		rec.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		rec.LastSeenAt, _ = time.Parse(time.RFC3339Nano, seen)
	} else {
		err := row.Scan(&rec.ID, &rec.UserID, &csrf, &rec.ExpiresAt, &rec.LastSeenAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
	}
	return &rec, base64.RawURLEncoding.EncodeToString(csrf), nil
}
