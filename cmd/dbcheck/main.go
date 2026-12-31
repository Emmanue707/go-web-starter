package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/notes"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
	if !isLocalDev(cfg) {
		fmt.Fprintln(os.Stderr, "refusing: dbcheck only runs in development against local databases")
		os.Exit(2)
	}

	clock.InitLocal()
	sqlDB, err := db.Open(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer sqlDB.Close()
	if err := db.Migrate(context.Background(), sqlDB, cfg.DBDriver, nil); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	userID, err := ensureBenchUser(ctx, sqlDB, cfg.DBDriver)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bench user: %v\n", err)
		os.Exit(1)
	}
	svc := notes.NewService(sqlDB, cfg, nil)
	if err := seedNotes(ctx, svc, userID, 5000); err != nil {
		fmt.Fprintf(os.Stderr, "seed: %v\n", err)
		os.Exit(1)
	}

	listQ := fmt.Sprintf(`SELECT id, user_id, title, body, status, created_at, updated_at FROM notes WHERE user_id = %d ORDER BY created_at DESC, id DESC LIMIT 20 OFFSET 0`, userID)
	filterQ := fmt.Sprintf(`SELECT id FROM notes WHERE user_id = %d AND status = 'active' ORDER BY created_at DESC, id DESC LIMIT 20`, userID)
	switch cfg.DBDriver {
	case "sqlite":
		printExplain(sqlDB, "EXPLAIN QUERY PLAN", listQ)
		printExplain(sqlDB, "EXPLAIN QUERY PLAN", filterQ)
	case "mysql":
		printExplain(sqlDB, "EXPLAIN", listQ)
		printExplain(sqlDB, "EXPLAIN", filterQ)
	default:
		fmt.Fprintf(os.Stderr, "unsupported driver %q\n", cfg.DBDriver)
		os.Exit(1)
	}
}

func ensureBenchUser(ctx context.Context, sqlDB *sql.DB, driver string) (int64, error) {
	var id int64
	err := sqlDB.QueryRowContext(ctx, `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&id)
	if err == nil {
		return id, nil
	}
	now := clock.Now().UTC()
	switch driver {
	case "sqlite":
		res, err := sqlDB.ExecContext(ctx,
			`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`,
			"bench@local.dev", "not-a-real-hash", now.Format(time.RFC3339Nano))
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	default:
		res, err := sqlDB.ExecContext(ctx,
			`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?)`,
			"bench@local.dev", "not-a-real-hash", now)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
}

func isLocalDev(cfg *config.Config) bool {
	if cfg.AppEnv != "development" && cfg.AppEnv != "test" {
		return false
	}
	dsn := strings.ToLower(cfg.DBDSN)
	if cfg.DBDriver == "sqlite" {
		return strings.Contains(dsn, "memory") || strings.Contains(dsn, ".db") || dsn == ""
	}
	return strings.Contains(dsn, "127.0.0.1") || strings.Contains(dsn, "localhost")
}

func seedNotes(ctx context.Context, svc *notes.Service, userID int64, n int) error {
	count, err := svc.Count(ctx, userID, "")
	if err != nil {
		return err
	}
	need := n - int(count)
	if need <= 0 {
		fmt.Printf("already have %d notes, skipping seed\n", count)
		return nil
	}
	for i := 0; i < need; i++ {
		title := fmt.Sprintf("Sample note %d", int(count)+i+1)
		if _, err := svc.Create(ctx, userID, title, "seed body"); err != nil {
			return err
		}
	}
	fmt.Printf("seeded %d notes (total target %d)\n", need, n)
	return nil
}

func printExplain(sqlDB *sql.DB, prefix, q string) {
	explainSQL := prefix + " " + q
	fmt.Println("---", prefix)
	rows, err := sqlDB.Query(explainSQL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "explain: %v\n", err)
		return
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			fmt.Fprintf(os.Stderr, "scan: %v\n", err)
			return
		}
		parts := make([]string, len(cols))
		for i, v := range vals {
			parts[i] = fmt.Sprint(v)
		}
		fmt.Println(strings.Join(parts, " | "))
	}
	fmt.Println("query:", q)
}
