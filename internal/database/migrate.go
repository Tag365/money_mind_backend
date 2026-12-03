package database

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The //go:embed line below makes the compiler copy every .sql file in
// migrations/ into the binary, so the server needs no files next to it.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate applies every migration in migrations/ that has not run yet, in
// file name order. Each file runs in its own transaction together with the
// row that records it, so a failed migration leaves nothing half done.
//
// Rules for migrations:
//   - Never edit a file once it ran anywhere you care about; add a new one.
//   - Number them: 0002_tags_parent.sql, 0003_..., so the order is clear.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		if err := applyMigration(ctx, pool, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, pool *pgxpool.Pool, name string) error {
	sql, err := migrationFiles.ReadFile(name)
	if err != nil {
		return err
	}

	return WithTx(ctx, pool, func(tx pgx.Tx) error {
		// The advisory lock makes two servers starting at the same time take
		// turns instead of running the same migration twice.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(4242)"); err != nil {
			return err
		}

		var applied bool
		err := tx.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", name,
		).Scan(&applied)
		if err != nil || applied {
			return err
		}

		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", name)
		return err
	})
}
