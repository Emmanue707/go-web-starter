package db_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/testutil"
)

func TestMigrateSQLite(t *testing.T) {
	sqlDB, cfg := testutil.SQLiteMemory(t)
	if err := db.Migrate(context.Background(), sqlDB, cfg.DBDriver, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='sessions'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("sessions table missing")
	}
}
