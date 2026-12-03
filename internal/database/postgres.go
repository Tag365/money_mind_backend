// Package database connects to PostgreSQL, runs migrations and offers a
// transaction helper. The SQL for each feature lives next to that feature
// (for example internal/account/store.go), not here.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a connection pool and pings the database. One
// *pgxpool.Pool is shared by the whole program; it is safe for concurrent use.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	return ConnectConfig(ctx, cfg)
}

// ConnectConfig is Connect for an already parsed config (tests use it to
// pick a schema).
func ConnectConfig(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// WithTx runs fn in a transaction: rollback if fn returns an error or panics,
// commit otherwise. defer handles unconditional cleanup, but commit-or-rollback
// depends on the outcome, so a helper taking a closure is the usual pattern.
//
//	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
//	    if _, err := tx.Exec(ctx, "INSERT ..."); err != nil {
//	        return err
//	    }
//	    _, err := tx.Exec(ctx, "UPDATE accounts SET balance_cents = ...")
//	    return err
//	})
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}
