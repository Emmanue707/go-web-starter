package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/config"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

func Open(cfg *config.Config) (*sql.DB, error) {
	driver, dsn, err := driverAndDSN(cfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	applyPool(sqlDB, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return sqlDB, nil
}

func applyPool(sqlDB *sql.DB, cfg *config.Config) {
	maxOpen := cfg.DBMaxOpenConns
	maxIdle := cfg.DBMaxIdleConns
	if cfg.DBDriver == "sqlite" {
		if maxOpen > 4 {
			maxOpen = 4
		}
		if maxIdle > 2 {
			maxIdle = 2
		}
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.DBConnMaxIdleTime)
}

func driverAndDSN(cfg *config.Config) (string, string, error) {
	switch cfg.DBDriver {
	case "sqlite":
		return "sqlite", sqliteDSN(cfg.DBDSN), nil
	case "mysql":
		dsn := cfg.DBDSN
		if !strings.Contains(dsn, "parseTime=") {
			sep := "?"
			if strings.Contains(dsn, "?") {
				sep = "&"
			}
			dsn += sep + "parseTime=true"
		}
		if !strings.Contains(dsn, "loc=") {
			sep := "?"
			if strings.Contains(dsn, "?") {
				sep = "&"
			}
			dsn += sep + "loc=UTC"
		}
		return "mysql", dsn, nil
	default:
		return "", "", fmt.Errorf("unsupported DB_DRIVER %q", cfg.DBDriver)
	}
}

func sqliteDSN(raw string) string {
	switch {
	case raw == ":memory:":
		raw = "file::memory:?cache=shared"
	case !strings.HasPrefix(raw, "file:"):
		raw = "file:" + raw
	}
	add := func(dsn, pragma string) string {
		key := "_pragma=" + strings.Split(pragma, "(")[0]
		if strings.Contains(dsn, key) {
			return dsn
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		return dsn + sep + "_pragma=" + pragma
	}
	raw = add(raw, "foreign_keys(1)")
	raw = add(raw, "journal_mode(WAL)")
	raw = add(raw, "busy_timeout(5000)")
	return raw
}

func Ping(ctx context.Context, sqlDB *sql.DB) error {
	return sqlDB.PingContext(ctx)
}

func DriverName(cfg *config.Config) string {
	return cfg.DBDriver
}
