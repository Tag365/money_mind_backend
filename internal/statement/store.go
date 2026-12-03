package statement

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"MoneyMindBackend/internal/database"
	"MoneyMindBackend/internal/httpx"
)

// The golden rule of this package (issue #2):
//
//	accounts.balance_cents == SUM(statements.amount_cents) for that account
//
// Every write to statements also adjusts balance_cents, in the same
// transaction, so the rule holds even if the server crashes halfway.

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const columns = `id, account_id, title, amount_cents, payment_date, use_date, note,
	recurrence_id, transfer_id, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanStatement(row rowScanner) (Statement, error) {
	var s Statement
	err := row.Scan(&s.ID, &s.AccountID, &s.Title, &s.AmountCents, &s.PaymentDate, &s.UseDate,
		&s.Note, &s.RecurrenceID, &s.TransferID, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

// List returns statements newest first, filtered by f.
func (s *PostgresStore) List(ctx context.Context, f Filter) ([]Statement, error) {
	// Dynamic WHERE clause; values go in args as $n placeholders.
	// `args...` spreads a slice into a variadic parameter.
	query := `SELECT ` + columns + ` FROM statements WHERE true`
	var args []any
	if f.AccountID != uuid.Nil {
		args = append(args, f.AccountID)
		query += fmt.Sprintf(" AND account_id = $%d", len(args))
	}
	if !f.From.IsZero() {
		args = append(args, f.From)
		query += fmt.Sprintf(" AND payment_date >= $%d", len(args))
	}
	if !f.To.IsZero() {
		args = append(args, f.To)
		query += fmt.Sprintf(" AND payment_date < $%d", len(args))
	}
	query += " ORDER BY payment_date DESC, created_at DESC LIMIT 500"
	// TODO: paginate instead of the fixed LIMIT (e.g. ?before=<payment_date>).

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list statements: %w", err)
	}
	defer rows.Close()

	list := []Statement{}
	for rows.Next() {
		st, err := scanStatement(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, st)
	}
	return list, rows.Err()
}

func (s *PostgresStore) Get(ctx context.Context, id uuid.UUID) (Statement, error) {
	st, err := scanStatement(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM statements WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Statement{}, ErrNotFound
	}
	if err != nil {
		return Statement{}, fmt.Errorf("get statement: %w", err)
	}
	return st, nil
}

// Create inserts a statement and adds its amount to the account's balance.
// Like account.Create, a retry with the same ID returns the existing
// statement with created == false and changes nothing.
func (s *PostgresStore) Create(ctx context.Context, in Input) (st Statement, created bool, err error) {
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// 1. Lock the account row (FOR UPDATE) so concurrent writes serialize.
		if err := lockOpenAccount(ctx, tx, in.AccountID); err != nil {
			return err
		}

		// 2. Insert; skip if this ID exists already (retried request).
		tag, err := tx.Exec(ctx, `
			INSERT INTO statements (id, account_id, title, amount_cents, payment_date, use_date, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (id) DO NOTHING`,
			in.ID, in.AccountID, in.Title, in.AmountCents, in.PaymentDate, in.UseDate, in.Note)
		if err != nil {
			return fmt.Errorf("insert statement: %w", err)
		}
		created = tag.RowsAffected() == 1

		// 3. Keep the golden rule.
		if created {
			if err := addToBalance(ctx, tx, in.AccountID, in.AmountCents); err != nil {
				return err
			}
		}

		st, err = scanStatement(tx.QueryRow(ctx, `SELECT `+columns+` FROM statements WHERE id = $1`, in.ID))
		return err
	})
	return st, created, err
}

// Update replaces a statement's fields and fixes the balances.
//
// EXERCISE (issue #2): implement it; TestStoreUpdate (remove its t.Skip) is
// the spec. Requirements:
//   - Unknown id: ErrNotFound. Target account closed or missing: ErrAccountClosed.
//   - The statement may move to another account; both balances must follow.
//   - Take the old amount from the stored row, not the caller's input.
//   - Concurrent updates must not lose a balance change, and two updates
//     moving statements between the same two accounts must not deadlock.
func (s *PostgresStore) Update(ctx context.Context, id uuid.UUID, in Input) (Statement, error) {
	return Statement{}, httpx.ErrNotImplemented
}

// Delete removes a statement and takes its amount out of the balance.
//
// EXERCISE (issue #2): implement it; TestStoreDelete is the spec. A second
// delete of the same id returns ErrNotFound and must not touch the balance
// again. Bonus: deleting one half of a transfer deletes both.
func (s *PostgresStore) Delete(ctx context.Context, id uuid.UUID) error {
	return httpx.ErrNotImplemented
}

// lockOpenAccount locks the account row for the rest of the transaction and
// fails with ErrAccountClosed if it is closed or does not exist.
func lockOpenAccount(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) error {
	var closed bool
	err := tx.QueryRow(ctx, `SELECT closed FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&closed)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && closed) {
		return ErrAccountClosed
	}
	return err
}

// addToBalance adds delta (may be negative) to the account's balance.
// Always call it inside the transaction that changes the statements.
func addToBalance(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, delta int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE accounts SET balance_cents = balance_cents + $2, updated_at = now()
		WHERE id = $1`, accountID, delta)
	if err != nil {
		return fmt.Errorf("update balance: %w", err)
	}
	return nil
}
