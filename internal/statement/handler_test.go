package statement

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// EXERCISE: these tests only cover input checking. Write a fakeStore like
// the one in internal/account/handler_test.go and add tests for create, get
// and delete going through the handler.

func TestCreateValidation(t *testing.T) {
	// A nil Store is fine here: invalid requests are rejected before the
	// handler touches the store. (A valid one would panic - try it!)
	h := NewHandler(nil)
	mux := http.NewServeMux()
	h.Register(mux)

	tests := []struct {
		name string
		body string
	}{
		{"empty", `{}`},
		{"no account", `{"id":"6f1c1f3e-8f39-4a43-9b7e-0d6f0a3b1a11","title":"Rent","amount_cents":-90000,
			"payment_date":"2026-01-01T00:00:00Z","use_date":"2026-01-01T00:00:00Z"}`},
		{"amount as float", `{"id":"6f1c1f3e-8f39-4a43-9b7e-0d6f0a3b1a11","account_id":"6f1c1f3e-8f39-4a43-9b7e-0d6f0a3b1a12",
			"title":"Rent","amount_cents":-900.5,"payment_date":"2026-01-01T00:00:00Z","use_date":"2026-01-01T00:00:00Z"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/statements", strings.NewReader(tt.body)))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestParseFilter(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/v1/statements?from=2026-01-01T00:00:00%2B01:00", nil)
	f, err := parseFilter(r)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC)
	if !f.From.Equal(want) {
		t.Errorf("From = %v, want %v", f.From, want)
	}

	r = httptest.NewRequest(http.MethodGet, "/v1/statements?account_id=nope", nil)
	if _, err := parseFilter(r); err == nil {
		t.Error("expected an error for a bad account_id")
	}
}
