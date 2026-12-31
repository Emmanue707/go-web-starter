package notes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/cache"
	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/pagination"
)

type Note struct {
	ID        int64
	UserID    int64
	Title     string
	Body      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Service struct {
	db       *sql.DB
	driver   string
	cache    cache.Cache
	cacheTTL time.Duration
}

func NewService(db *sql.DB, cfg *config.Config, c cache.Cache) *Service {
	return &Service{
		db:       db,
		driver:   cfg.DBDriver,
		cache:    c,
		cacheTTL: cfg.CacheTTL,
	}
}

func (s *Service) InvalidateCache(ctx context.Context, userID int64) {
	if s.cache == nil {
		return
	}
	s.cache.DeletePrefix(ctx, countKeyPrefix(userID))
}

func (s *Service) Count(ctx context.Context, userID int64, status string) (int64, error) {
	key := countCacheKey(userID, status)
	if s.cache != nil {
		if raw, ok := s.cache.Get(ctx, key); ok {
			n, err := strconv.ParseInt(string(raw), 10, 64)
			if err == nil {
				return n, nil
			}
		}
	}
	var n int64
	var err error
	if status == "" {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes WHERE user_id = ?`, userID).Scan(&n)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notes WHERE user_id = ? AND status = ?`, userID, status).Scan(&n)
	}
	if err != nil {
		return 0, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, key, []byte(strconv.FormatInt(n, 10)), s.cacheTTL)
	}
	return n, nil
}

func countCacheKey(userID int64, status string) string {
	return fmt.Sprintf("notes:count:%d:%s", userID, status)
}

func countKeyPrefix(userID int64) string {
	return fmt.Sprintf("notes:count:%d:", userID)
}

func (s *Service) ListOffset(ctx context.Context, userID int64, status string, page, perPage int) ([]Note, pagination.Offset, error) {
	total, err := s.Count(ctx, userID, status)
	if err != nil {
		return nil, pagination.Offset{}, err
	}
	p := pagination.NewOffset(page, perPage, total)
	rows, err := s.queryList(ctx, userID, status, p.PerPage, p.OffsetRows(), false, "", "")
	if err != nil {
		return nil, p, err
	}
	defer rows.Close()
	out, err := scanNotes(s.driver, rows)
	return out, p, err
}

func (s *Service) queryList(ctx context.Context, userID int64, status string, limit, offset int, keyset bool, cursorCreated, cursorID string) (*sql.Rows, error) {
	if keyset {
		if s.driver == "sqlite" {
			return s.db.QueryContext(ctx, `
				SELECT id, user_id, title, body, status, created_at, updated_at FROM notes
				WHERE user_id = ? AND status = ?
				  AND (created_at < ? OR (created_at = ? AND id < ?))
				ORDER BY created_at DESC, id DESC LIMIT ?`,
				userID, status, cursorCreated, cursorCreated, cursorID, limit)
		}
		return s.db.QueryContext(ctx, `
			SELECT id, user_id, title, body, status, created_at, updated_at FROM notes
			WHERE user_id = ? AND status = ?
			  AND (created_at < ? OR (created_at = ? AND id < ?))
			ORDER BY created_at DESC, id DESC LIMIT ?`,
			userID, status, cursorCreated, cursorCreated, cursorID, limit)
	}
	q := `SELECT id, user_id, title, body, status, created_at, updated_at FROM notes WHERE user_id = ?`
	args := []any{userID}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	return s.db.QueryContext(ctx, q, args...)
}

func scanNotes(driver string, rows *sql.Rows) ([]Note, error) {
	var out []Note
	for rows.Next() {
		var n Note
		var created, updated sql.NullString
		if driver == "sqlite" {
			if err := rows.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &n.Status, &created, &updated); err != nil {
				return nil, err
			}
			n.CreatedAt = parseNoteTime(created.String)
			n.UpdatedAt = parseNoteTime(updated.String)
		} else {
			if err := rows.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
				return nil, err
			}
			n.CreatedAt = n.CreatedAt.UTC()
			n.UpdatedAt = n.UpdatedAt.UTC()
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func parseNoteTime(raw string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, _ = time.Parse("2006-01-02 15:04:05.999999999Z07:00", raw)
	}
	return t.UTC()
}

func (s *Service) Get(ctx context.Context, userID, id int64) (*Note, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, title, body, status, created_at, updated_at FROM notes WHERE id = ? AND user_id = ?`,
		id, userID)
	var n Note
	if s.driver == "sqlite" {
		var created, updated string
		if err := row.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &n.Status, &created, &updated); err != nil {
			if err == sql.ErrNoRows {
				return nil, nil
			}
			return nil, err
		}
		n.CreatedAt = parseNoteTime(created)
		n.UpdatedAt = parseNoteTime(updated)
	} else {
		if err := row.Scan(&n.ID, &n.UserID, &n.Title, &n.Body, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
			if err == sql.ErrNoRows {
				return nil, nil
			}
			return nil, err
		}
	}
	return &n, nil
}

func (s *Service) Create(ctx context.Context, userID int64, title, body string) (int64, error) {
	now := clock.Now().UTC()
	status := "active"
	var res sql.Result
	var err error
	switch s.driver {
	case "sqlite":
		res, err = s.db.ExecContext(ctx, `
			INSERT INTO notes (user_id, title, body, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			userID, title, body, status, formatUTC(s.driver, now), formatUTC(s.driver, now))
	default:
		res, err = s.db.ExecContext(ctx, `
			INSERT INTO notes (user_id, title, body, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			userID, title, body, status, now, now)
	}
	if err != nil {
		return 0, err
	}
	s.InvalidateCache(ctx, userID)
	return res.LastInsertId()
}

func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	s.InvalidateCache(ctx, userID)
	return nil
}

func formatUTC(driver string, t time.Time) string {
	if driver == "sqlite" {
		return t.UTC().Format(time.RFC3339Nano)
	}
	return t.UTC().Format("2006-01-02 15:04:05.999999")
}

func DecodeCursor(cursor string) (created string, id string, err error) {
	if cursor == "" {
		return "", "", nil
	}
	var parts struct {
		C string `json:"c"`
		I int64  `json:"i"`
	}
	if err := json.Unmarshal([]byte(cursor), &parts); err != nil {
		return "", "", err
	}
	return parts.C, strconv.FormatInt(parts.I, 10), nil
}

func EncodeCursor(n Note) string {
	raw, _ := json.Marshal(struct {
		C string `json:"c"`
		I int64  `json:"i"`
	}{C: n.CreatedAt.UTC().Format(time.RFC3339Nano), I: n.ID})
	return string(raw)
}
