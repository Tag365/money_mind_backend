package account

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"MoneyMindBackend/internal/database/dbtest"
)

// These tests run real SQL. They are skipped unless TEST_DATABASE_URL is set
// (`make itest` does that).

func TestStoreCreateWithOpeningBalance(t *testing.T) {
	pool := dbtest.New(t)
	store := NewPostgresStore(pool)
	ctx := context.Background()

	in := CreateInput{ID: uuid.New(), Name: "Checking", Type: Debit, OpeningBalanceCents: 50_00}
	a, created, err := store.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !created || a.BalanceCents != 50_00 {
		t.Fatalf("got created=%v balance=%d, want true 5000", created, a.BalanceCents)
	}

	// The opening balance statement must exist and match the balance.
	var sum int64
	err = pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0) FROM statements WHERE account_id = $1`, a.ID).Scan(&sum)
	if err != nil {
		t.Fatal(err)
	}
	if sum != a.BalanceCents {
		t.Errorf("statements sum to %d, balance is %d", sum, a.BalanceCents)
	}

	// A retry with the same ID changes nothing.
	again, created, err := store.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if created || again.BalanceCents != 50_00 {
		t.Errorf("retry: created=%v balance=%d, want false 5000", created, again.BalanceCents)
	}
}

func TestStoreUpdateAndGet(t *testing.T) {
	store := NewPostgresStore(dbtest.New(t))
	ctx := context.Background()

	a, _, err := store.Create(ctx, CreateInput{ID: uuid.New(), Name: "Visa", Type: CreditCard})
	if err != nil {
		t.Fatal(err)
	}

	day := 15
	if _, err := store.Update(ctx, a.ID, UpdateInput{Name: "Visa Gold", ClosingDay: &day, Closed: true}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Visa Gold" || got.ClosingDay == nil || *got.ClosingDay != 15 || !got.Closed {
		t.Errorf("unexpected account after update: %+v", got)
	}

	if _, err := store.Get(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(unknown) error = %v, want ErrNotFound", err)
	}
}
