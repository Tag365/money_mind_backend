package statement

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"MoneyMindBackend/internal/account"
	"MoneyMindBackend/internal/database/dbtest"
)

// Integration tests: skipped unless TEST_DATABASE_URL is set (`make itest`).

// newAccount creates an account with a zero balance and returns its ID.
func newAccount(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	a, _, err := account.NewPostgresStore(pool).Create(context.Background(),
		account.CreateInput{ID: uuid.New(), Name: "Test", Type: account.Debit})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func balance(t *testing.T, pool *pgxpool.Pool, accountID uuid.UUID) int64 {
	t.Helper()
	var b int64
	if err := pool.QueryRow(context.Background(),
		`SELECT balance_cents FROM accounts WHERE id = $1`, accountID).Scan(&b); err != nil {
		t.Fatal(err)
	}
	return b
}

func input(accountID uuid.UUID, cents int64) Input {
	now := time.Now()
	return Input{ID: uuid.New(), AccountID: accountID, Title: "Coffee", AmountCents: cents,
		PaymentDate: now, UseDate: now}
}

func TestStoreCreate(t *testing.T) {
	pool := dbtest.New(t)
	store := NewPostgresStore(pool)
	ctx := context.Background()
	acc := newAccount(t, pool)

	in := input(acc, -350)
	if _, created, err := store.Create(ctx, in); err != nil || !created {
		t.Fatalf("Create: created=%v err=%v", created, err)
	}
	if got := balance(t, pool, acc); got != -350 {
		t.Errorf("balance = %d, want -350", got)
	}

	// Retry: no second statement, balance unchanged.
	if _, created, err := store.Create(ctx, in); err != nil || created {
		t.Fatalf("retry: created=%v err=%v", created, err)
	}
	if got := balance(t, pool, acc); got != -350 {
		t.Errorf("balance after retry = %d, want -350", got)
	}

	// Unknown account.
	if _, _, err := store.Create(ctx, input(uuid.New(), 1)); !errors.Is(err, ErrAccountClosed) {
		t.Errorf("unknown account: err = %v, want ErrAccountClosed", err)
	}
}

func TestStoreUpdate(t *testing.T) {
	t.Skip("EXERCISE: implement PostgresStore.Update, then delete this line")

	pool := dbtest.New(t)
	store := NewPostgresStore(pool)
	ctx := context.Background()
	a, b := newAccount(t, pool), newAccount(t, pool)

	in := input(a, -1000)
	if _, _, err := store.Create(ctx, in); err != nil {
		t.Fatal(err)
	}

	// Change the amount on the same account.
	in.AmountCents = -1500
	if _, err := store.Update(ctx, in.ID, in); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, pool, a); got != -1500 {
		t.Errorf("after amount change: balance a = %d, want -1500", got)
	}

	// Move it to account b.
	in.AccountID = b
	if _, err := store.Update(ctx, in.ID, in); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, pool, a); got != 0 {
		t.Errorf("after move: balance a = %d, want 0", got)
	}
	if got := balance(t, pool, b); got != -1500 {
		t.Errorf("after move: balance b = %d, want -1500", got)
	}

	if _, err := store.Update(ctx, uuid.New(), in); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: err = %v, want ErrNotFound", err)
	}
}

func TestStoreDelete(t *testing.T) {
	t.Skip("EXERCISE: implement PostgresStore.Delete, then delete this line")

	pool := dbtest.New(t)
	store := NewPostgresStore(pool)
	ctx := context.Background()
	acc := newAccount(t, pool)

	in := input(acc, 2500)
	if _, _, err := store.Create(ctx, in); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, in.ID); err != nil {
		t.Fatal(err)
	}
	if got := balance(t, pool, acc); got != 0 {
		t.Errorf("balance = %d, want 0", got)
	}

	// Deleting twice (e.g. a double tap in the app) must not change the
	// balance a second time.
	if err := store.Delete(ctx, in.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
	if got := balance(t, pool, acc); got != 0 {
		t.Errorf("balance after second delete = %d, want 0", got)
	}
}
