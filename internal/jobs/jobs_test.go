package jobs_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/jobs"
	"github.com/Emmanue707/go-web-starter/internal/testutil"
)

func TestJobRetryBackoff(t *testing.T) {
	clock.InitLocal()
	sqlDB, cfg := testutil.SQLiteMemory(t)
	store := jobs.NewStore(sqlDB, cfg)
	ctx := context.Background()

	id, err := store.Enqueue(ctx, "default", "email.send", map[string]string{"to": "a@b.c"}, time.Now().UTC(), 5)
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.Claim(ctx, "test-worker", "default")
	if err != nil || job == nil {
		t.Fatalf("claim: job=%v err=%v", job, err)
	}
	retry, err := store.MarkFailed(ctx, job, assertErr("boom"))
	if err != nil || !retry {
		t.Fatalf("retry=%v err=%v", retry, err)
	}
	row := sqlDB.QueryRow(`SELECT attempts, status, run_at FROM jobs WHERE id = ?`, id)
	var attempts int
	var status string
	var runAt string
	if err := row.Scan(&attempts, &status, &runAt); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || status != jobs.StatusPending {
		t.Fatalf("attempts=%d status=%q", attempts, status)
	}
}

func TestWorkerProcessesJob(t *testing.T) {
	clock.InitLocal()
	sqlDB, cfg := testutil.SQLiteMemory(t)
	store := jobs.NewStore(sqlDB, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	payload, _ := json.Marshal(map[string]string{"to": "x@y.z", "subject": "t", "body": "b"})
	_, err := store.Enqueue(ctx, "default", "email.send", json.RawMessage(payload), time.Now().UTC(), 3)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	w := jobs.NewWorker(store, 1, 10*time.Millisecond, time.Minute, "t", log)
	jobs.RegisterDefaultHandlers(w, log)
	go func() { _ = w.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		err := sqlDB.QueryRow(`SELECT status FROM jobs LIMIT 1`).Scan(&status)
		if err == nil && status == jobs.StatusDone {
			cancel()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job did not complete")
}

type assertErr string

func (e assertErr) Error() string { return string(e) }
