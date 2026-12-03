// Package dbtest gives integration tests a fresh, migrated database.
//
// Tests that use it are skipped unless TEST_DATABASE_URL is set, so
// `go test ./...` works without PostgreSQL. `make itest` sets it.
package dbtest

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"MoneyMindBackend/internal/database"
)

// New returns a pool connected to an empty schema of its own, with all
// migrations applied. The schema is dropped when the test ends, so tests
// never see each other's data and can run in parallel.
func New(t *testing.T) *pgxpool.Pool {
	// t.Helper marks this as a helper: failures are reported at the line in
	// the test that called New, not in here.
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; run `make itest` for integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	schema := fmt.Sprintf("test_%s_%d", sanitize(t.Name()), time.Now().UnixNano())

	admin, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	// Every connection of this pool looks in our schema first.
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := database.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// t.Cleanup runs after the test (and its subtests) finished.
	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		admin, err := database.Connect(ctx, url)
		if err != nil {
			t.Logf("cleanup connect: %v", err)
			return
		}
		defer admin.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Logf("drop schema: %v", err)
		}
	})
	return pool
}

// sanitize turns a test name like "TestCreate/with_balance" into something
// usable in a schema name.
func sanitize(name string) string {
	name = strings.ToLower(name)
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	s := b.String()
	if len(s) > 30 {
		s = s[:30]
	}
	return s
}
