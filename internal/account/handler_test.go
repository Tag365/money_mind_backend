package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeStore keeps accounts in a map. It lets the handler tests run in
// milliseconds without a database; the SQL is tested in store_test.go.
type fakeStore struct {
	accounts map[uuid.UUID]Account
}

func newFakeStore() *fakeStore {
	return &fakeStore{accounts: map[uuid.UUID]Account{}}
}

func (f *fakeStore) List(context.Context) ([]Account, error) {
	list := []Account{}
	for _, a := range f.accounts {
		list = append(list, a)
	}
	return list, nil
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (Account, error) {
	a, ok := f.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return a, nil
}

func (f *fakeStore) Create(_ context.Context, in CreateInput) (Account, bool, error) {
	if a, ok := f.accounts[in.ID]; ok {
		return a, false, nil
	}
	a := Account{ID: in.ID, Name: in.Name, Type: in.Type, BalanceCents: in.OpeningBalanceCents,
		ClosingDay: in.ClosingDay, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	f.accounts[a.ID] = a
	return a, true, nil
}

func (f *fakeStore) Update(_ context.Context, id uuid.UUID, in UpdateInput) (Account, error) {
	a, ok := f.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	a.Name, a.ClosingDay, a.Closed = in.Name, in.ClosingDay, in.Closed
	f.accounts[id] = a
	return a, nil
}

// do sends one request through the handler's routes and returns the response.
func do(t *testing.T, h *Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateAccount(t *testing.T) {
	h := NewHandler(newFakeStore())
	id := uuid.New()
	body := `{"id":"` + id.String() + `","name":"Checking","type":"debit","opening_balance_cents":12345}`

	rec := do(t, h, http.MethodPost, "/v1/accounts", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", rec.Code, rec.Body)
	}

	var got Account
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Name != "Checking" || got.BalanceCents != 12345 {
		t.Errorf("unexpected account: %+v", got)
	}

	// Sending the same request again (a retry) must not create a second one.
	rec = do(t, h, http.MethodPost, "/v1/accounts", body)
	if rec.Code != http.StatusOK {
		t.Errorf("retry status = %d, want 200", rec.Code)
	}
}

func TestCreateAccountValidation(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name string
		body string
	}{
		{"empty body", ``},
		{"missing id", `{"name":"A","type":"debit"}`},
		{"missing name", `{"id":"` + id + `","type":"debit"}`},
		{"bad type", `{"id":"` + id + `","name":"A","type":"savings"}`},
		{"bad closing day", `{"id":"` + id + `","name":"A","type":"credit_card","closing_day":32}`},
		{"unknown field", `{"id":"` + id + `","name":"A","type":"debit","balance":5}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, NewHandler(newFakeStore()), http.MethodPost, "/v1/accounts", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestGetAccountNotFound(t *testing.T) {
	rec := do(t, NewHandler(newFakeStore()), http.MethodGet, "/v1/accounts/"+uuid.NewString(), "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}

	rec = do(t, NewHandler(newFakeStore()), http.MethodGet, "/v1/accounts/not-a-uuid", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}
