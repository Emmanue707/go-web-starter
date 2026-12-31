package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/users"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
	if !isLocal(cfg) {
		fmt.Fprintln(os.Stderr, "refusing: seedload only runs against local/dev databases")
		os.Exit(2)
	}

	email := envOr("LOADTEST_EMAIL", "loadtest@local.dev")
	password := envOr("LOADTEST_PASSWORD", "loadtest-password-12")

	clock.InitLocal()
	sqlDB, err := db.Open(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer sqlDB.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx, sqlDB, cfg.DBDriver, nil); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}

	store := users.NewStore(sqlDB, cfg)
	existing, err := store.ByEmail(ctx, email)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lookup: %v\n", err)
		os.Exit(1)
	}
	if existing != nil {
		fmt.Printf("load-test user already exists: %s (id %d)\n", email, existing.ID)
		return
	}

	limiter := auth.NewConcurrencyLimiter(cfg.PasswordHashConcurrency, cfg.PasswordHashBusyTimeout)
	hasher := auth.NewHasher(auth.DefaultParams(cfg.PasswordArgon2MemoryKiB), limiter)
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hash: %v\n", err)
		os.Exit(1)
	}
	id, err := store.Create(ctx, email, hash)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("created load-test user %s (id %d)\n", email, id)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func isLocal(cfg *config.Config) bool {
	if cfg.AppEnv != "development" && cfg.AppEnv != "test" {
		return false
	}
	dsn := strings.ToLower(cfg.DBDSN)
	if cfg.DBDriver == "sqlite" {
		return strings.Contains(dsn, "memory") || strings.Contains(dsn, ".db") || strings.Contains(dsn, "/data/")
	}
	return strings.Contains(dsn, "127.0.0.1") || strings.Contains(dsn, "localhost") || strings.Contains(dsn, "mysql")
}
