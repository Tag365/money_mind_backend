package httpx

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Middleware wraps a handler with extra behaviour. Because it takes and
// returns an http.Handler, middleware can be stacked like onion layers:
//
//	handler = Logger(log)(Recoverer(RequireToken(token)(mux)))
type Middleware func(http.Handler) http.Handler

// Logger logs one line per request with its status and duration.
func Logger(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration", time.Since(start),
			)
		})
	}
}

// statusRecorder remembers the status code a handler wrote. Embedding
// http.ResponseWriter promotes its methods; WriteHeader shadows one. This is
// composition, not inheritance: there is no virtual dispatch back into it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Recoverer turns a panic in a handler into a 500 instead of a dropped
// connection, and logs it.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v) // the standard library uses this on purpose
				}
				slog.ErrorContext(r.Context(), "panic", "value", v, "path", r.URL.Path)
				WriteJSON(w, http.StatusInternalServerError, &Error{
					Status: http.StatusInternalServerError, Code: "internal", Message: "internal server error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// RequireToken rejects requests without "Authorization: Bearer <token>".
//
// A single shared token is the simplest auth that works for a personal,
// self-hosted server reached over a VPN (issue #5). Swapping it for per-device
// tokens or accounts later only changes this function.
func RequireToken(token string) Middleware {
	want := []byte(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			// ConstantTimeCompare takes as long for a wrong first character
			// as for a wrong last one, so the token can't be guessed by timing.
			if !ok || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
				WriteJSON(w, http.StatusUnauthorized, &Error{
					Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing or invalid bearer token",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
