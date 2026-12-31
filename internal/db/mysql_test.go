package db_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
)

func TestMigrateMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	cfg := &config.Config{
		DBDriver:          "mysql",
		DBDSN:             dsn,
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    2,
		DBConnMaxLifetime: 30 * time.Minute,
		DBConnMaxIdleTime: 5 * time.Minute,
	}
	sqlDB, err := db.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(context.Background(), sqlDB, "mysql", slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}
