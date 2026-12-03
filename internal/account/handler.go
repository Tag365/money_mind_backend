package account

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"MoneyMindBackend/internal/httpx"
)

// Store is what the handler needs from storage. Interfaces are satisfied
// structurally (like TS, unlike Java), so the convention is to declare them
// at the consumer, small, rather than next to the implementation.
// PostgresStore satisfies it without mentioning it; tests use a fake.
type Store interface {
	List(ctx context.Context) ([]Account, error)
	Get(ctx context.Context, id uuid.UUID) (Account, error)
	Create(ctx context.Context, in CreateInput) (Account, bool, error)
	Update(ctx context.Context, id uuid.UUID, in UpdateInput) (Account, error)
}

type Handler struct {
	store Store
}

func NewHandler(store Store) *Handler {
	return &Handler{store: store}
}

// Register adds the account routes to mux.
//
// Accounts are closed (PUT with "closed": true), not deleted, because their
// statements must stay.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/accounts", h.list)
	mux.HandleFunc("POST /v1/accounts", h.create)
	mux.HandleFunc("GET /v1/accounts/{id}", h.get)
	mux.HandleFunc("PUT /v1/accounts/{id}", h.update)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.store.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, accounts)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a, err := h.store.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	a, created, err := h.store.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	// 201 for a new account, 200 when a retry found the existing one.
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, a)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in UpdateInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a, err := h.store.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a)
}

// pathID parses the {id} part of the URL pattern.
func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, httpx.BadRequest("id in the path must be a UUID")
	}
	return id, nil
}
