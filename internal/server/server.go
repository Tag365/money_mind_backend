// Package server wires all feature handlers into one http.Handler.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"MoneyMindBackend/internal/account"
	"MoneyMindBackend/internal/httpx"
	"MoneyMindBackend/internal/statement"
)

// New builds the routing tree:
//
//	GET /health            public, for Docker and uptime checks
//	/v1/...                needs the bearer token
func New(logger *slog.Logger, pool *pgxpool.Pool, apiToken string) http.Handler {
	// Routes under /v1. Since Go 1.22 the standard ServeMux understands
	// methods and path parameters ("GET /v1/accounts/{id}"), so no router
	// library is needed.
	v1 := http.NewServeMux()
	account.NewHandler(account.NewPostgresStore(pool)).Register(v1)
	statement.NewHandler(statement.NewPostgresStore(pool)).Register(v1)
	// TODO(#3): register tags, recurrences, settings, totals and export here.

	root := http.NewServeMux()
	root.Handle("GET /health", healthHandler(pool))
	root.Handle("/v1/", httpx.RequireToken(apiToken)(v1))

	// Middleware listed last runs first: Logger sees every request.
	var h http.Handler = root
	h = httpx.Recoverer(h)
	h = httpx.Logger(logger)(h)
	return h
}

// Pinger is the one method of *pgxpool.Pool the health check needs. Asking
// for a small interface instead of the concrete type lets tests pass a fake.
type Pinger interface {
	Ping(ctx context.Context) error
}

func healthHandler(db Pinger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "down"})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "up"})
	})
}
