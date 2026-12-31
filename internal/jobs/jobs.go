package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
)

const (
	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

type Job struct {
	ID          int64
	Queue       string
	Type        string
	Payload     json.RawMessage
	Status      string
	Attempts    int
	MaxAttempts int
	RunAt       time.Time
	LockedAt    sql.NullTime
	LockedBy    sql.NullString
	LastError   sql.NullString
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Store struct {
	db     *sql.DB
	driver string
}

func NewStore(db *sql.DB, cfg *config.Config) *Store {
	return &Store{db: db, driver: cfg.DBDriver}
}

func (s *Store) Enqueue(ctx context.Context, queue, typ string, payload any, runAt time.Time, maxAttempts int) (int64, error) {
	if queue == "" {
		queue = "default"
	}
	if maxAttempts < 1 {
		maxAttempts = 5
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	now := clock.Now().UTC()
	if runAt.IsZero() {
		runAt = now
	}
	var res sql.Result
	switch s.driver {
	case "sqlite":
		res, err = s.db.ExecContext(ctx, `
			INSERT INTO jobs (queue, type, payload, status, max_attempts, run_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			queue, typ, string(raw), StatusPending, maxAttempts, formatTime(s.driver, runAt), formatTime(s.driver, now), formatTime(s.driver, now))
	default:
		res, err = s.db.ExecContext(ctx, `
			INSERT INTO jobs (queue, type, payload, status, max_attempts, run_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			queue, typ, raw, StatusPending, maxAttempts, runAt, now, now)
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

type Handler func(ctx context.Context, payload json.RawMessage) error

type Worker struct {
	store *Store
	log   interface {
		Info(string, ...any)
		Error(string, ...any)
	}
	concurrency  int
	pollInterval time.Duration
	staleAfter   time.Duration
	workerID     string
	handlers     map[string]Handler
}

func NewWorker(store *Store, concurrency int, pollInterval, staleAfter time.Duration, workerID string, log interface {
	Info(string, ...any)
	Error(string, ...any)
}) *Worker {
	if concurrency < 1 {
		concurrency = 2
	}
	return &Worker{
		store:        store,
		concurrency:  concurrency,
		pollInterval: pollInterval,
		staleAfter:   staleAfter,
		workerID:     workerID,
		handlers:     make(map[string]Handler),
		log:          log,
	}
}

func (w *Worker) Register(typ string, h Handler) {
	w.handlers[typ] = h
}

func (w *Worker) Run(ctx context.Context) error {
	sem := make(chan struct{}, w.concurrency)
	var wg sync.WaitGroup
	waitInflight := func() error {
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return err
		}
		return nil
	}
	for {
		if err := w.store.RecoverStale(ctx, w.staleAfter); err != nil && w.log != nil {
			w.log.Error("stale job recovery", "error", err)
		}
		select {
		case <-ctx.Done():
			return waitInflight()
		default:
		}
		job, err := w.store.Claim(ctx, w.workerID, "default")
		if err != nil {
			return err
		}
		if job == nil {
			select {
			case <-ctx.Done():
				return waitInflight()
			case <-time.After(w.pollInterval):
				continue
			}
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(j *Job) {
			defer func() {
				<-sem
				wg.Done()
			}()
			w.process(ctx, j)
		}(job)
	}
}

func (w *Worker) process(ctx context.Context, job *Job) {
	handler, ok := w.handlers[job.Type]
	if !ok {
		_ = w.store.FailPermanent(ctx, job.ID, fmt.Errorf("unknown job type %q", job.Type))
		return
	}
	err := handler(ctx, job.Payload)
	if err == nil {
		_ = w.store.MarkDone(ctx, job.ID)
		if w.log != nil {
			w.log.Info("job done", "id", job.ID, "type", job.Type)
		}
		return
	}
	retry, scheduleErr := w.store.MarkFailed(ctx, job, err)
	if scheduleErr != nil {
		if w.log != nil {
			w.log.Error("job fail update", "error", scheduleErr)
		}
		return
	}
	if retry {
		if w.log != nil {
			w.log.Info("job retry scheduled", "id", job.ID, "type", job.Type, "attempts", job.Attempts+1)
		}
	} else if w.log != nil {
		w.log.Error("job failed permanently", "id", job.ID, "type", job.Type, "error", err)
	}
}

func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := time.Duration(1<<min(attempt, 6)) * time.Second
	jitter := time.Duration(rand.Int63n(int64(base / 2)))
	return base + jitter
}

func formatTime(driver string, t time.Time) string {
	if driver == "sqlite" {
		return t.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
	}
	return t.UTC().Format("2006-01-02 15:04:05.999999")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
