// Package httpx holds small HTTP helpers shared by all handlers: reading and
// writing JSON, turning errors into responses, and middleware.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// Error is an error that knows which HTTP response it should become.
// Handlers return it for problems caused by the client (bad input, missing
// resource). Any other error is treated as a bug and becomes a 500.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`    // stable, for the app to switch on
	Message string `json:"message"` // human readable
}

func (e *Error) Error() string { return e.Message }

// Helpers for the common cases.
func BadRequest(msg string) *Error { return &Error{http.StatusBadRequest, "bad_request", msg} }
func NotFound(msg string) *Error   { return &Error{http.StatusNotFound, "not_found", msg} }
func Conflict(msg string) *Error   { return &Error{http.StatusConflict, "conflict", msg} }

// ErrNotImplemented marks endpoints that are still exercises.
var ErrNotImplemented = &Error{http.StatusNotImplemented, "not_implemented", "not implemented yet"}

// WriteJSON writes v as a JSON response with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status line is already sent, so all we can do is log.
		slog.Error("write json response", "err", err)
	}
}

// WriteError sends err to the client. *Error values (also when wrapped with
// fmt.Errorf("...: %w", err)) become their own status; anything else is
// logged and hidden behind a generic 500, so internals never leak.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var httpErr *Error
	if errors.As(err, &httpErr) {
		WriteJSON(w, httpErr.Status, httpErr)
		return
	}
	slog.ErrorContext(r.Context(), "internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	WriteJSON(w, http.StatusInternalServerError, &Error{
		Status: http.StatusInternalServerError, Code: "internal", Message: "internal server error",
	})
}

// maxBodyBytes caps request bodies so a client can't exhaust memory.
const maxBodyBytes = 1 << 20 // 1 MiB

// DecodeJSON reads the request body into dst. Unknown fields are rejected,
// which catches typos like "ammount_cents" in the app early.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return BadRequest("request body is empty")
		}
		return BadRequest(fmt.Sprintf("invalid JSON: %v", err))
	}
	if dec.More() {
		return BadRequest("request body must contain a single JSON object")
	}
	return nil
}
