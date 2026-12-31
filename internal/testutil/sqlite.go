package testutil

import (
	"context"
	"database/sql"
	"log/slog"
	"testing"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
)

func SQLiteMemory(t *testing.T) (*sql.DB, *config.Config) {
	t.Helper()
	cfg := &config.Config{
		DBDriver:           "sqlite",
		DBDSN:              ":memory:",
		DBMaxOpenConns:     2,
		DBMaxIdleConns:     1,
		DBConnMaxLifetime:  30 * time.Minute,
		DBConnMaxIdleTime:  5 * time.Minute,
		CacheTTL:           15 * time.Minute,
		CacheMaxEntries:    100,
		CacheSweepInterval: time.Minute,
		AppEnv:             "test",
		SessionAbsoluteTTL: time.Hour,
	}
	sqlDB, err := db.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(context.Background(), sqlDB, "sqlite", slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return sqlDB, cfg
}
