package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
)

func (s *Store) Claim(ctx context.Context, workerID, queue string) (*Job, error) {
	now := clock.Now().UTC()
	for {
		job, err := s.claimOne(ctx, workerID, queue, now)
		if err != nil {
			return nil, err
		}
		if job != nil {
			return job, nil
		}
		return nil, nil
	}
}

func (s *Store) claimOne(ctx context.Context, workerID, queue string, now time.Time) (*Job, error) {
	switch s.driver {
	case "sqlite":
		return s.claimSQLite(ctx, workerID, queue, now)
	default:
		return s.claimMySQL(ctx, workerID, queue, now)
	}
}

func (s *Store) claimSQLite(ctx context.Context, workerID, queue string, now time.Time) (*Job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
		SELECT id FROM jobs
		WHERE status = ? AND queue = ? AND run_at <= ?
		ORDER BY run_at, id
		LIMIT 1`,
		StatusPending, queue, formatTime(s.driver, now))
	var id int64
	if err := row.Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	nowStr := formatTime(s.driver, now)
	res, err := tx.ExecContext(ctx, `
		UPDATE jobs SET status = ?, locked_at = ?, locked_by = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		StatusRunning, nowStr, workerID, nowStr, id, StatusPending)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getByID(ctx, id)
}

func (s *Store) claimMySQL(ctx context.Context, workerID, queue string, now time.Time) (*Job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
		SELECT id FROM jobs
		WHERE status = ? AND queue = ? AND run_at <= ?
		ORDER BY run_at, id
		LIMIT 1
		FOR UPDATE SKIP LOCKED`,
		StatusPending, queue, now)
	var id int64
	if err := row.Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE jobs SET status = ?, locked_at = ?, locked_by = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		StatusRunning, now, workerID, now, id, StatusPending)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.getByID(ctx, id)
}

func (s *Store) getByID(ctx context.Context, id int64) (*Job, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, queue, type, payload, status, attempts, max_attempts, run_at, locked_at, locked_by, last_error, created_at, updated_at
		FROM jobs WHERE id = ?`, id)
	return scanJob(s.driver, row)
}

func scanJob(driver string, row *sql.Row) (*Job, error) {
	var j Job
	var payload []byte
	var runAt, lockedAt, createdAt, updatedAt sql.NullString
	var lockedBy, lastErr sql.NullString
	err := row.Scan(&j.ID, &j.Queue, &j.Type, &payload, &j.Status, &j.Attempts, &j.MaxAttempts,
		&runAt, &lockedAt, &lockedBy, &lastErr, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	j.Payload = json.RawMessage(payload)
	j.RunAt = parseTime(driver, runAt.String)
	if lockedAt.Valid {
		j.LockedAt = sql.NullTime{Time: parseTime(driver, lockedAt.String), Valid: true}
	}
	j.LockedBy = sql.NullString{String: lockedBy.String, Valid: lockedBy.Valid}
	j.LastError = sql.NullString{String: lastErr.String, Valid: lastErr.Valid}
	j.CreatedAt = parseTime(driver, createdAt.String)
	j.UpdatedAt = parseTime(driver, updatedAt.String)
	return &j, nil
}

func parseTime(driver, raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	if driver == "sqlite" {
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t
		}
	}
	if t, err := time.Parse("2006-01-02 15:04:05.999999", raw); err == nil {
		return t.UTC()
	}
	t, _ := time.Parse(time.RFC3339Nano, raw)
	return t.UTC()
}

func (s *Store) MarkDone(ctx context.Context, id int64) error {
	now := clock.Now().UTC()
	switch s.driver {
	case "sqlite":
		_, err := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, locked_at = NULL, locked_by = NULL, updated_at = ? WHERE id = ?`,
			StatusDone, formatTime(s.driver, now), id)
		return err
	default:
		_, err := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, locked_at = NULL, locked_by = NULL, updated_at = ? WHERE id = ?`,
			StatusDone, now, id)
		return err
	}
}

func (s *Store) FailPermanent(ctx context.Context, id int64, err error) error {
	now := clock.Now().UTC()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	switch s.driver {
	case "sqlite":
		_, e := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, last_error = ?, locked_at = NULL, locked_by = NULL, updated_at = ? WHERE id = ?`,
			StatusFailed, msg, formatTime(s.driver, now), id)
		return e
	default:
		_, e := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, last_error = ?, locked_at = NULL, locked_by = NULL, updated_at = ? WHERE id = ?`,
			StatusFailed, msg, now, id)
		return e
	}
}

func (s *Store) MarkFailed(ctx context.Context, job *Job, runErr error) (retry bool, err error) {
	attempts := job.Attempts + 1
	msg := ""
	if runErr != nil {
		msg = runErr.Error()
	}
	now := clock.Now().UTC()
	if attempts >= job.MaxAttempts {
		if e := s.FailPermanent(ctx, job.ID, runErr); e != nil {
			return false, e
		}
		return false, nil
	}
	next := now.Add(Backoff(attempts))
	switch s.driver {
	case "sqlite":
		_, err = s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, attempts = ?, last_error = ?, run_at = ?,
				locked_at = NULL, locked_by = NULL, updated_at = ?
			WHERE id = ?`,
			StatusPending, attempts, msg, formatTime(s.driver, next), formatTime(s.driver, now), job.ID)
	default:
		_, err = s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, attempts = ?, last_error = ?, run_at = ?,
				locked_at = NULL, locked_by = NULL, updated_at = ?
			WHERE id = ?`,
			StatusPending, attempts, msg, next, now, job.ID)
	}
	return true, err
}

func (s *Store) RecoverStale(ctx context.Context, after time.Duration) error {
	cutoff := clock.Now().UTC().Add(-after)
	switch s.driver {
	case "sqlite":
		_, err := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, locked_at = NULL, locked_by = NULL, updated_at = ?
			WHERE status = ? AND locked_at IS NOT NULL AND locked_at < ?`,
			StatusPending, formatTime(s.driver, clock.Now().UTC()), StatusRunning, formatTime(s.driver, cutoff))
		return err
	default:
		_, err := s.db.ExecContext(ctx, `
			UPDATE jobs SET status = ?, locked_at = NULL, locked_by = NULL, updated_at = ?
			WHERE status = ? AND locked_at IS NOT NULL AND locked_at < ?`,
			StatusPending, clock.Now().UTC(), StatusRunning, cutoff)
		return err
	}
}

func RegisterDefaultHandlers(w *Worker, log interface {
	Info(string, ...any)
}) {
	w.Register("email.send", func(ctx context.Context, payload json.RawMessage) error {
		var p struct {
			To      string `json:"to"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			return err
		}
		if log != nil {
			log.Info("email.send stub", "to", p.To, "subject", p.Subject)
		}
		return nil
	})
	w.Register("notes.export", func(ctx context.Context, payload json.RawMessage) error {
		var p struct {
			UserID int64 `json:"user_id"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			return fmt.Errorf("payload: %w", err)
		}
		if log != nil {
			log.Info("notes.export stub", "user_id", p.UserID)
		}
		return nil
	})
}
