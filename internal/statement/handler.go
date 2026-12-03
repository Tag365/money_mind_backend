package statement

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"MoneyMindBackend/internal/httpx"
)

type Store interface {
	List(ctx context.Context, f Filter) ([]Statement, error)
	Get(ctx context.Context, id uuid.UUID) (Statement, error)
	Create(ctx context.Context, in Input) (Statement, bool, error)
	Update(ctx context.Context, id uuid.UUID, in Input) (Statement, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type Handler struct {
	store Store
}

func NewHandler(store Store) *Handler {
	return &Handler{store: store}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/statements", h.list)
	mux.HandleFunc("POST /v1/statements", h.create)
	mux.HandleFunc("GET /v1/statements/{id}", h.get)
	mux.HandleFunc("PUT /v1/statements/{id}", h.update)
	mux.HandleFunc("DELETE /v1/statements/{id}", h.delete)
	// TODO(#3): POST /v1/transfers, POST /v1/statements/bulk (imports).
}

// list handles GET /v1/statements?account_id=...&from=...&to=...
// from and to are RFC 3339 timestamps, e.g. 2026-01-01T00:00:00+01:00.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	list, err := h.store.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func parseFilter(r *http.Request) (Filter, error) {
	q := r.URL.Query()
	var f Filter
	var err error
	if v := q.Get("account_id"); v != "" {
		if f.AccountID, err = uuid.Parse(v); err != nil {
			return f, httpx.BadRequest("account_id must be a UUID")
		}
	}
	if v := q.Get("from"); v != "" {
		if f.From, err = time.Parse(time.RFC3339, v); err != nil {
			return f, httpx.BadRequest("from must be an RFC 3339 timestamp")
		}
	}
	if v := q.Get("to"); v != "" {
		if f.To, err = time.Parse(time.RFC3339, v); err != nil {
			return f, httpx.BadRequest("to must be an RFC 3339 timestamp")
		}
	}
	return f, nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.store.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, created, err := h.store.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, st)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in.ID = id // the path wins over the body
	if err := in.Validate(); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.store.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.store.Delete(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, httpx.BadRequest("id in the path must be a UUID")
	}
	return id, nil
}
