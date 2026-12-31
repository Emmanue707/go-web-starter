package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	migfs "github.com/Emmanue707/go-web-starter/migrations"
)

func Migrate(ctx context.Context, sqlDB *sql.DB, driver string, log *slog.Logger) error {
	if err := ensureSchemaMigrations(ctx, sqlDB, driver); err != nil {
		return err
	}
	files, err := listMigrationFiles(driver)
	if err != nil {
		return err
	}
	applied, err := loadAppliedVersions(ctx, sqlDB)
	if err != nil {
		return err
	}
	for _, f := range files {
		if applied[f.version] {
			continue
		}
		body, err := migfs.FS.ReadFile(f.name)
		if err != nil {
			return err
		}
		if err := execMigration(ctx, sqlDB, driver, f.version, string(body)); err != nil {
			return fmt.Errorf("migration %d: %w", f.version, err)
		}
		if log != nil {
			log.Info("migration applied",
				"version", f.version,
				"at", clock.FormatDateTime(clock.Now()),
				"driver", driver,
			)
		}
	}
	return nil
}

type migFile struct {
	version int
	name    string
}

func listMigrationFiles(driver string) ([]migFile, error) {
	dir := driver
	if driver != "sqlite" && driver != "mysql" {
		return nil, fmt.Errorf("unknown driver %q", driver)
	}
	entries, err := fs.ReadDir(migfs.FS, dir)
	if err != nil {
		return nil, err
	}
	var out []migFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		verStr := strings.SplitN(e.Name(), "_", 2)[0]
		ver, err := strconv.Atoi(verStr)
		if err != nil {
			return nil, fmt.Errorf("migration filename %q: invalid version", e.Name())
		}
		out = append(out, migFile{version: ver, name: path.Join(dir, e.Name())})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

func ensureSchemaMigrations(ctx context.Context, sqlDB *sql.DB, driver string) error {
	var ddl string
	switch driver {
	case "sqlite":
		ddl = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`
	case "mysql":
		ddl = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INT PRIMARY KEY,
			applied_at DATETIME(6) NOT NULL
		)`
	default:
		return fmt.Errorf("unknown driver %q", driver)
	}
	_, err := sqlDB.ExecContext(ctx, ddl)
	return err
}

func loadAppliedVersions(ctx context.Context, sqlDB *sql.DB) (map[int]bool, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return map[int]bool{}, nil
	}
	defer rows.Close()
	out := make(map[int]bool)
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

func execMigration(ctx context.Context, sqlDB *sql.DB, driver string, version int, sqlText string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range splitSQLStatements(sqlText) {
		if stmt == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}

	now := clock.Now().UTC()
	var recErr error
	switch driver {
	case "sqlite":
		_, recErr = tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, now.Format(timeRFC3339Nano))
	case "mysql":
		_, recErr = tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, now)
	default:
		recErr = fmt.Errorf("unknown driver")
	}
	if recErr != nil {
		return recErr
	}
	return tx.Commit()
}

const timeRFC3339Nano = "2006-01-02T15:04:05.999999999Z07:00"

func splitSQLStatements(sqlText string) []string {
	var out []string
	var b strings.Builder
	lines := strings.Split(sqlText, "\n")
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			stmt := strings.TrimSpace(b.String())
			stmt = strings.TrimSuffix(stmt, ";")
			out = append(out, stmt)
			b.Reset()
		}
	}
	if s := strings.TrimSpace(b.String()); s != "" {
		out = append(out, strings.TrimSuffix(s, ";"))
	}
	return out
}
