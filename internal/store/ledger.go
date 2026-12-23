package store

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrNameTaken       = errors.New("name already in use")
	ErrAccountInUse    = errors.New("the account has transactions")
	ErrUnknownAccount  = errors.New("unknown account")
	ErrUnknownCategory = errors.New("unknown category")
)

const (
	Checking   = "checking"
	CreditCard = "credit_card"
)

type Account struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	Name string    `json:"name"`
}

type Category struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type Transaction struct {
	ID uuid.UUID `json:"id"`
	TransactionInput
}

type TransactionInput struct {
	AccountID   uuid.UUID  `json:"account_id"`
	CategoryID  *uuid.UUID `json:"category_id"`
	Date        Date       `json:"date"`
	AmountCents int64      `json:"amount_cents"` // negative when money goes out
	Description string     `json:"description"`
}

// Date is a calendar day. A time zone would move some purchases to the day before.
type Date struct{ day time.Time }

func ParseDate(s string) (Date, error) {
	day, err := time.Parse(time.DateOnly, s)
	return Date{day}, err
}

func (d Date) String() string               { return d.day.Format(time.DateOnly) }
func (d Date) Year() int                    { return d.day.Year() }
func (d Date) DaysUntil(end Date) int       { return int(end.day.Sub(d.day) / (24 * time.Hour)) }
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func (d *Date) UnmarshalText(text []byte) (err error) {
	*d, err = ParseDate(string(text))
	return err
}

func (d Date) DateValue() (pgtype.Date, error) { return pgtype.Date{Time: d.day, Valid: true}, nil }

func (d *Date) ScanDate(v pgtype.Date) error {
	d.day = v.Time
	return nil
}

func (s *Store) Accounts(ctx context.Context, userID uuid.UUID) ([]Account, error) {
	return list[Account](ctx, s, userID, `
		SELECT id, kind, name FROM accounts WHERE user_id = $1 ORDER BY created_at, id`)
}

func (s *Store) CreateAccount(ctx context.Context, userID uuid.UUID, kind, name string) (Account, error) {
	return one[Account](ctx, s, userID, `
		INSERT INTO accounts (user_id, kind, name) VALUES ($1, $2, $3) RETURNING id, kind, name`, kind, name)
}

func (s *Store) RenameAccount(ctx context.Context, userID, id uuid.UUID, name string) (Account, error) {
	return one[Account](ctx, s, userID, `
		UPDATE accounts SET name = $3 WHERE user_id = $1 AND id = $2 RETURNING id, kind, name`, id, name)
}

func (s *Store) DeleteAccount(ctx context.Context, userID, id uuid.UUID) error {
	err := s.delete(ctx, userID, `DELETE FROM accounts WHERE user_id = $1 AND id = $2`, id)
	if errors.Is(err, ErrUnknownAccount) { // the reference that failed is the one to this account
		return ErrAccountInUse
	}
	return err
}

func (s *Store) Categories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	return list[Category](ctx, s, userID, `
		SELECT id, name FROM categories WHERE user_id = $1 ORDER BY name COLLATE "pt-BR-x-icu"`)
}

func (s *Store) CreateCategory(ctx context.Context, userID uuid.UUID, name string) (Category, error) {
	return one[Category](ctx, s, userID, `
		INSERT INTO categories (user_id, name) VALUES ($1, $2) RETURNING id, name`, name)
}

func (s *Store) RenameCategory(ctx context.Context, userID, id uuid.UUID, name string) (Category, error) {
	return one[Category](ctx, s, userID, `
		UPDATE categories SET name = $3 WHERE user_id = $1 AND id = $2 RETURNING id, name`, id, name)
}

// DeleteCategory keeps the transactions, which stay without a category.
func (s *Store) DeleteCategory(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `DELETE FROM categories WHERE user_id = $1 AND id = $2`, id)
}

const transactionColumns = `id, account_id, category_id, date, amount_cents, description`

// Transactions returns those from one day to another, both included.
func (s *Store) Transactions(ctx context.Context, userID uuid.UUID, from, to Date) ([]Transaction, error) {
	return list[Transaction](ctx, s, userID, `
		SELECT `+transactionColumns+` FROM transactions
		WHERE user_id = $1 AND date BETWEEN $2 AND $3
		ORDER BY date DESC, created_at DESC, id`, from, to)
}

// CreateTransaction does nothing when the ID already exists, and returns the stored transaction.
// The app repeats a request whose answer was lost, and that must not undo a later edit.
func (s *Store) CreateTransaction(ctx context.Context, userID uuid.UUID, t Transaction) (stored Transaction, created bool, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		stored, err = query[Transaction](ctx, tx, `
			INSERT INTO transactions (user_id, id, account_id, category_id, date, amount_cents, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (user_id, id) DO NOTHING
			RETURNING `+transactionColumns,
			userID, t.ID, t.AccountID, t.CategoryID, t.Date, t.AmountCents, t.Description)
		if created = err == nil; !errors.Is(err, ErrNotFound) {
			return err
		}
		stored, err = query[Transaction](ctx, tx, `
			SELECT `+transactionColumns+` FROM transactions WHERE user_id = $1 AND id = $2`, userID, t.ID)
		return err
	})
	return stored, created, known(err)
}

func (s *Store) UpdateTransaction(ctx context.Context, userID, id uuid.UUID, t TransactionInput) (Transaction, error) {
	return one[Transaction](ctx, s, userID, `
		UPDATE transactions
		SET account_id = $3, category_id = $4, date = $5, amount_cents = $6, description = $7, updated_at = now()
		WHERE user_id = $1 AND id = $2 RETURNING `+transactionColumns,
		id, t.AccountID, t.CategoryID, t.Date, t.AmountCents, t.Description)
}

func (s *Store) DeleteTransaction(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `DELETE FROM transactions WHERE user_id = $1 AND id = $2`, id)
}

// In the helpers below, $1 is always the user.

func list[T any](ctx context.Context, s *Store, userID uuid.UUID, sql string, args ...any) (all []T, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, append([]any{userID}, args...)...)
		if err != nil {
			return err
		}
		all, err = pgx.CollectRows(rows, pgx.RowToStructByPos[T])
		return err
	})
	return all, err
}

func one[T any](ctx context.Context, s *Store, userID uuid.UUID, sql string, args ...any) (row T, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		row, err = query[T](ctx, tx, sql, append([]any{userID}, args...)...)
		return err
	})
	return row, known(err)
}

func query[T any](ctx context.Context, tx pgx.Tx, sql string, args ...any) (row T, err error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return row, err
	}
	row, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	return row, err
}

func (s *Store) delete(ctx context.Context, userID uuid.UUID, sql string, args ...any) error {
	err := s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, append([]any{userID}, args...)...)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
	return known(err)
}

// known names the constraint errors that the user can cause.
func known(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "accounts_user_id_lower_idx", "categories_user_id_lower_idx":
		return ErrNameTaken
	case "transactions_user_id_account_id_fkey":
		return ErrUnknownAccount
	case "transactions_user_id_category_id_fkey":
		return ErrUnknownCategory
	}
	return err
}
