package store

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrNameTaken       = errors.New("name already in use")
	ErrAccountInUse    = errors.New("the account has transactions or fixed expenses")
	ErrUnknownAccount  = errors.New("unknown account")
	ErrUnknownCategory = errors.New("unknown category")
	ErrStaleReview     = errors.New("something changed since the review of this file")
	ErrDeleted         = errors.New("it was deleted")
	ErrNotLatest       = errors.New("undo the later imports of this account first")
)

type Account struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	DueDay     *int      `json:"due_day"` // the last two only for cards
	LimitCents *int64    `json:"limit_cents"`
}

const accountColumns = `id, kind, name, due_day, limit_cents`

const selectAccounts = `SELECT ` + accountColumns + ` FROM accounts WHERE user_id = $1 ORDER BY created_at, id`

type Category struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Icon string    `json:"icon"` // the app draws it
}

type Transaction struct {
	ID uuid.UUID `json:"id"`
	TransactionInput
	Installment *Installment `json:"installment"`
	Expected    bool         `json:"expected"` // a future instalment that no statement confirmed
	cycle       *date.Month  // given by the bank
}

type TransactionInput struct {
	AccountID   uuid.UUID      `json:"account_id"`
	CategoryID  *uuid.UUID     `json:"category_id"`
	Date        date.Date      `json:"date"`
	AmountCents int64          `json:"amount_cents"` // negative when money goes out
	Kind        string         `json:"kind"`         // see package statement
	Description string         `json:"description"`
	FixedID     *uuid.UUID     `json:"fixed_id"`  // the fixed expense that it pays
	GoalID      *uuid.UUID     `json:"goal_id"`   // whose money pays it, instead of the cycle
	PersonID    *uuid.UUID     `json:"person_id"` // who gave back the money of a repayment
	Shares      []budget.Share `json:"shares"`    // the parts of other people. An edit without them keeps the ones that exist.
}

type Installment struct {
	PlanID uuid.UUID `json:"plan_id"`
	Number int       `json:"number"`
	Count  int       `json:"count"`
}

func (s *Store) Accounts(ctx context.Context, userID uuid.UUID) ([]Account, error) {
	return list[Account](ctx, s, userID, selectAccounts)
}

func (s *Store) CreateAccount(ctx context.Context, userID uuid.UUID, kind, name string) (Account, error) {
	return one[Account](ctx, s, userID, `
		INSERT INTO accounts (user_id, kind, name) VALUES ($1, $2, $3) RETURNING `+accountColumns, kind, name)
}

func (s *Store) RenameAccount(ctx context.Context, userID, id uuid.UUID, name string) (Account, error) {
	return one[Account](ctx, s, userID, `
		UPDATE accounts SET name = $3 WHERE user_id = $1 AND id = $2 RETURNING `+accountColumns, id, name)
}

func (s *Store) DeleteAccount(ctx context.Context, userID, id uuid.UUID) error {
	err := known(s.as(ctx, userID, func(tx pgx.Tx) error {
		if err := setDueDay(ctx, tx, userID, id, nil, nil); err != nil { // the cycles may stop following this card
			return err
		}
		// What ended still explains the past, and must not hold the account.
		if _, err := tx.Exec(ctx, `
			UPDATE fixed_expenses f SET account_id = NULL WHERE user_id = $1 AND account_id = $2 AND 0 = (
				SELECT amount_cents FROM fixed_amounts a WHERE a.user_id = $1 AND a.fixed_id = f.id ORDER BY from_cycle DESC LIMIT 1)`, userID, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM accounts WHERE user_id = $1 AND id = $2`, userID, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	}))
	if errors.Is(err, ErrUnknownAccount) { // the reference that failed is the one to this account
		return ErrAccountInUse
	}
	return err
}

func (s *Store) Categories(ctx context.Context, userID uuid.UUID) ([]Category, error) {
	return list[Category](ctx, s, userID, `
		SELECT id, name, icon FROM categories WHERE user_id = $1 ORDER BY name COLLATE "pt-BR-x-icu"`)
}

func (s *Store) CreateCategory(ctx context.Context, userID uuid.UUID, name, icon string) (Category, error) {
	return one[Category](ctx, s, userID, `
		INSERT INTO categories (user_id, name, icon) VALUES ($1, $2, $3) RETURNING id, name, icon`, name, icon)
}

// UpdateCategory keeps the icon when it is empty.
func (s *Store) UpdateCategory(ctx context.Context, userID, id uuid.UUID, name, icon string) (Category, error) {
	return one[Category](ctx, s, userID, `
		UPDATE categories SET name = $3, icon = coalesce(nullif($4, ''), icon) WHERE user_id = $1 AND id = $2 RETURNING id, name, icon`, id, name, icon)
}

// DeleteCategory keeps the transactions, which stay without a category.
func (s *Store) DeleteCategory(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `DELETE FROM categories WHERE user_id = $1 AND id = $2`, id)
}

const selectShares = `coalesce((SELECT jsonb_agg(jsonb_build_object('person_id', s.person_id, 'amount_cents', s.amount_cents) ORDER BY s.person_id)
			FROM shares s WHERE s.user_id = t.user_id AND s.transaction_id = t.id), '[]')`

const selectTransactions = `
	SELECT t.id, t.account_id, t.category_id, t.date, t.amount_cents, t.kind, t.description, t.expected, t.plan_id, t.installment, p.count,
		t.fixed_id, coalesce(t.goal_id, p.goal_id), t.cycle, t.person_id, ` + selectShares + `
	FROM transactions t LEFT JOIN plans p ON p.user_id = t.user_id AND p.id = t.plan_id
	WHERE t.user_id = $1 `

func scanTransaction(row pgx.CollectableRow) (t Transaction, err error) {
	var plan *uuid.UUID
	var number, count *int
	err = row.Scan(&t.ID, &t.AccountID, &t.CategoryID, &t.Date, &t.AmountCents, &t.Kind, &t.Description, &t.Expected, &plan, &number, &count,
		&t.FixedID, &t.GoalID, &t.cycle, &t.PersonID, &t.Shares)
	if plan != nil {
		t.Installment = &Installment{PlanID: *plan, Number: *number, Count: *count}
	}
	return t, err
}

// Transactions returns those from one day to another, both included.
func (s *Store) Transactions(ctx context.Context, userID uuid.UUID, from, to date.Date) (all []Transaction, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectTransactions+`AND t.date BETWEEN $2 AND $3
			ORDER BY t.date DESC, t.created_at DESC, t.id`, userID, from, to)
		if err != nil {
			return err
		}
		all, err = pgx.CollectRows(rows, scanTransaction)
		return err
	})
	return all, err
}

func transaction(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) (Transaction, error) {
	rows, err := tx.Query(ctx, selectTransactions+`AND t.id = $2`, userID, id)
	if err != nil {
		return Transaction{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanTransaction)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CreateTransaction does nothing when the ID already exists, and returns the stored transaction.
// The app repeats a request whose answer was lost, and that must not undo a later edit, nor
// bring back what was deleted since then. Only restore does it.
func (s *Store) CreateTransaction(ctx context.Context, userID, id uuid.UUID, t TransactionInput, restore bool) (stored Transaction, created bool, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		if err := notDeleted(ctx, tx, userID, id, restore); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO transactions (user_id, id, account_id, category_id, date, amount_cents, kind, description, store, fixed_id, person_id, goal_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, CASE WHEN $12::uuid IS NULL THEN $10::uuid END, $11, $12) ON CONFLICT (user_id, id) DO NOTHING`,
			userID, id, t.AccountID, t.CategoryID, t.Date, t.AmountCents, t.Kind, t.Description, statement.Store(t.Description), t.FixedID, payer(t.Kind, t.PersonID),
			payingGoal(t.Kind, t.GoalID))
		if err != nil {
			return err
		}
		if created = tag.RowsAffected() == 1; created {
			if err := notDeleted(ctx, tx, userID, id, restore); err != nil { // while this one waited for it
				return err
			}
			if err := t.people(ctx, tx, userID, id); err != nil {
				return err
			}
		}
		stored, err = transaction(ctx, tx, userID, id)
		return err
	})
	return stored, created, known(err)
}

func (s *Store) UpdateTransaction(ctx context.Context, userID, id uuid.UUID, t TransactionInput) (stored Transaction, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		before, err := transaction(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE transactions
			SET account_id = $3, category_id = $4, date = $5, amount_cents = $6, kind = $7, description = $8, updated_at = now(),
				fixed_id = CASE WHEN plan_id IS NULL AND $12::uuid IS NULL THEN $10::uuid END, person_id = $11,
				goal_id = CASE WHEN plan_id IS NULL THEN $12::uuid END,
				cycle = CASE WHEN date = $5 AND account_id = $3 THEN cycle END, -- another day decides again
				-- The name given by the bank keeps identifying the store.
				store = CASE WHEN description = $8 OR EXISTS (SELECT FROM import_entries e WHERE e.user_id = $1 AND e.transaction_id = $2)
					THEN store ELSE $9 END
			WHERE user_id = $1 AND id = $2`,
			userID, id, t.AccountID, t.CategoryID, t.Date, t.AmountCents, t.Kind, t.Description, statement.Store(t.Description), t.FixedID, payer(t.Kind, t.PersonID),
			payingGoal(t.Kind, t.GoalID)); err != nil {
			return err
		}
		if t.Shares == nil && (t.Kind == statement.Expense || t.Kind == statement.Refund) {
			t.Shares = budget.Split(before.Shares, before.AmountCents, t.AmountCents)
		}
		if err := t.people(ctx, tx, userID, id); err != nil {
			return err
		}
		if before.Installment != nil { // the goal pays the whole purchase
			if _, err := tx.Exec(ctx, `UPDATE plans SET goal_id = $3 WHERE user_id = $1 AND id = $2`, userID, before.Installment.PlanID, payingGoal(t.Kind, t.GoalID)); err != nil {
				return err
			}
		}
		if stored, err = transaction(ctx, tx, userID, id); err != nil || stored.Installment == nil {
			return err
		}
		// The rest of the purchase follows the category, and a change of whose it is.
		if _, err := tx.Exec(ctx, `
			UPDATE transactions SET category_id = $3 WHERE user_id = $1 AND plan_id = $2 AND expected`,
			userID, stored.Installment.PlanID, t.CategoryID); err != nil {
			return err
		}
		if budget.SameShares(before.Shares, stored.Shares) {
			return nil
		}
		return followShares(ctx, tx, userID, stored.Installment.PlanID, stored.Shares, stored.AmountCents)
	})
	return stored, known(err)
}

// people records the ones involved in a transaction that is already stored.
func (t TransactionInput) people(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) error {
	if t.Kind == statement.Repayment && t.PersonID != nil {
		if _, err := tx.Exec(ctx, reopen, userID, *t.PersonID); err != nil {
			return err
		}
	}
	return setShares(ctx, tx, userID, id, t.Shares)
}

// storeCategory is the category that the user last gave to a purchase in a store.
type storeCategory struct {
	Store      string
	CategoryID uuid.UUID
}

func (s *Store) lastCategories(ctx context.Context, userID uuid.UUID, stores []string) ([]storeCategory, error) {
	return list[storeCategory](ctx, s, userID, `
		SELECT DISTINCT ON (store) store, category_id FROM transactions
		WHERE user_id = $1 AND store = ANY($2) AND store <> '' AND category_id IS NOT NULL
		ORDER BY store, updated_at DESC, id`, stores)
}

func (s *Store) DeleteTransaction(ctx context.Context, userID, id uuid.UUID) error {
	return s.forever(ctx, userID, id, `DELETE FROM transactions WHERE user_id = $1 AND id = $2`)
}

// forever deletes, and remembers the ID. Also of what does not exist, because a slow phone may
// have given up on something that is still on its way.
func (s *Store) forever(ctx context.Context, userID, id uuid.UUID, sql string) error {
	found := false
	err := s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, userID, id)
		if err != nil {
			return err
		}
		found = tag.RowsAffected() > 0
		_, err = tx.Exec(ctx, `INSERT INTO deleted (user_id, id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, id)
		return err
	})
	if err == nil && !found {
		return ErrNotFound
	}
	return err
}

func notDeleted(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID, restore bool) error {
	if restore {
		_, err := tx.Exec(ctx, `DELETE FROM deleted WHERE user_id = $1 AND id = $2`, userID, id)
		return err
	}
	var gone bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM deleted WHERE user_id = $1 AND id = $2)`, userID, id).Scan(&gone)
	if err == nil && gone {
		return ErrDeleted
	}
	return err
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
	case "links_user_id_friend_id_key":
		return ErrLinked
	case "accounts_user_id_lower_idx", "categories_user_id_lower_idx", "people_user_id_lower_idx":
		return ErrNameTaken
	case "transactions_user_id_account_id_fkey", "plans_user_id_account_id_fkey", "imports_user_id_account_id_fkey",
		"fixed_expenses_user_id_account_id_fkey":
		return ErrUnknownAccount
	case "transactions_user_id_person_id_fkey", "shares_user_id_person_id_fkey":
		return ErrUnknownPerson
	case "transactions_user_id_goal_id_fkey", "plans_user_id_goal_id_fkey", "goal_moves_user_id_goal_id_fkey":
		return ErrUnknownGoal
	case "transactions_user_id_fixed_id_fkey":
		return ErrUnknownFixed
	case "transactions_user_id_category_id_fkey", "fixed_expenses_user_id_category_id_fkey":
		return ErrUnknownCategory
	case "import_entries_pkey", "import_entries_user_id_transaction_id_idx":
		return ErrStaleReview
	}
	return err
}
