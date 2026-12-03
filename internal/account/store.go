package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"MoneyMindBackend/internal/database"
)

// OpeningBalanceTitle is the title of the statement created with an account.
const OpeningBalanceTitle = "Opening balance"

// PostgresStore implements Store with SQL. It is the only code in this
// package that knows about the database.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// columns is shared by every SELECT so scanAccount always gets the same order.
const columns = `id, name, type, balance_cents, closed, closing_day, created_at, updated_at`

// rowScanner is satisfied by both pgx.Row (one row) and pgx.Rows (a loop).
type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccount(row rowScanner) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Name, &a.Type, &a.BalanceCents, &a.Closed, &a.ClosingDay, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

func (s *PostgresStore) List(ctx context.Context) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM accounts ORDER BY closed, name`)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	// Start with an empty (not nil) slice so an empty list is JSON [] not null.
	accounts := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	// rows.Err reports errors that ended the loop early. Easy to forget!
	return accounts, rows.Err()
}

func (s *PostgresStore) Get(ctx context.Context, id uuid.UUID) (Account, error) {
	a, err := scanAccount(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM accounts WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get account: %w", err)
	}
	return a, nil
}

// Create inserts the account and, if requested, its opening balance statement
// in one transaction. created is false when an account with this ID already
// existed (a retried request); then nothing is written and the existing
// account is returned.
func (s *PostgresStore) Create(ctx context.Context, in CreateInput) (a Account, created bool, err error) {
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// ON CONFLICT DO NOTHING + RowsAffected tells us whether the row is new
		// without a separate SELECT that could race with another request.
		tag, err := tx.Exec(ctx, `
			INSERT INTO accounts (id, name, type, closing_day, balance_cents)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (id) DO NOTHING`,
			in.ID, in.Name, in.Type, in.ClosingDay, in.OpeningBalanceCents)
		if err != nil {
			return fmt.Errorf("insert account: %w", err)
		}
		created = tag.RowsAffected() == 1

		if created && in.OpeningBalanceCents != 0 {
			// The balance was set above, so this statement and the balance
			// agree from the very first moment.
			now := time.Now()
			_, err := tx.Exec(ctx, `
				INSERT INTO statements (id, account_id, title, amount_cents, payment_date, use_date)
				VALUES ($1, $2, $3, $4, $5, $5)`,
				uuid.New(), in.ID, OpeningBalanceTitle, in.OpeningBalanceCents, now)
			if err != nil {
				return fmt.Errorf("insert opening balance: %w", err)
			}
		}

		a, err = scanAccount(tx.QueryRow(ctx, `SELECT `+columns+` FROM accounts WHERE id = $1`, in.ID))
		return err
	})
	return a, created, err
}

func (s *PostgresStore) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (Account, error) {
	a, err := scanAccount(s.pool.QueryRow(ctx, `
		UPDATE accounts
		SET name = $2, closing_day = $3, closed = $4, updated_at = now()
		WHERE id = $1
		RETURNING `+columns,
		id, in.Name, in.ClosingDay, in.Closed))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("update account: %w", err)
	}
	return a, nil
}
