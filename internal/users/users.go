package users

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
)

var ErrEmailTaken = errors.New("email already registered")

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

type Store struct {
	db     *sql.DB
	driver string
}

func NewStore(db *sql.DB, cfg *config.Config) *Store {
	return &Store{db: db, driver: cfg.DBDriver}
}

func (s *Store) Create(ctx context.Context, email, passwordHash string) (int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	now := clock.Now().UTC()
	var res sql.Result
	var err error
	switch s.driver {
	case "sqlite":
		res, err = s.db.ExecContext(ctx,
			`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`,
			email, passwordHash, now.Format(time.RFC3339Nano))
	default:
		res, err = s.db.ExecContext(ctx,
			`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`,
			email, passwordHash, now)
	}
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrEmailTaken
		}
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE email = ?`, email)
	return scanUser(s.driver, row)
}

func (s *Store) ByID(ctx context.Context, id int64) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, created_at FROM users WHERE id = ?`, id)
	return scanUser(s.driver, row)
}

func scanUser(driver string, row *sql.Row) (*User, error) {
	var u User
	if driver == "sqlite" {
		var created string
		err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &created)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			return nil, err
		}
		t, _ := time.Parse(time.RFC3339Nano, created)
		u.CreatedAt = t.UTC()
		return &u, nil
	}
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return &u, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
