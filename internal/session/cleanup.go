package session

import (
	"context"
	"log/slog"
	"time"
)

func RunCleanup(ctx context.Context, store *Store, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := store.CleanupExpired(ctx)
			if err != nil && log != nil {
				log.Error("session cleanup", "error", err)
				continue
			}
			if n > 0 && log != nil {
				log.Info("session cleanup", "removed", n)
			}
		}
	}
}
