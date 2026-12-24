package store

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

const (
	ActionCreate = "create"
	ActionLink   = "link"   // confirms something recorded before
	ActionIgnore = "ignore" // stays out, now and in the next files
)

type Import struct {
	ID        uuid.UUID `json:"id"`
	AccountID uuid.UUID `json:"account_id"`
	From      date.Date `json:"from"`
	To        date.Date `json:"to"`
	CreatedAt time.Time `json:"created_at"`
	Created   int       `json:"created"`
	Linked    int       `json:"linked"`
	Ignored   int       `json:"ignored"`
	Latest    bool      `json:"latest"` // of its account, the only one that can be undone
}

type ImportInput struct {
	ID        uuid.UUID    `json:"id"`
	AccountID uuid.UUID    `json:"account_id"`
	From      date.Date    `json:"from"`
	To        date.Date    `json:"to"`
	Items     []ImportItem `json:"items"`
	Opening   *int64       `json:"opening_cents"` // see Background
}

type ImportItem struct {
	Key           string                 `json:"key"`
	Action        string                 `json:"action"`
	TransactionID *uuid.UUID             `json:"transaction_id"` // the one to link
	CategoryID    *uuid.UUID             `json:"category_id"`
	Date          date.Date              `json:"date"`
	AmountCents   int64                  `json:"amount_cents"`
	Kind          string                 `json:"kind"`
	Description   string                 `json:"description"`
	Installment   *statement.Installment `json:"installment"`
	FixedID       *uuid.UUID             `json:"fixed_id"`
	PersonID      *uuid.UUID             `json:"person_id"`
	Shares        []budget.Share         `json:"shares"`
}

// Background is what the review of a statement needs to know.
type Background struct {
	Known      map[string]bool // keys of entries that were already imported
	Recorded   []statement.Recorded
	Categories map[string]uuid.UUID         // last one of each store
	Fixed      map[string]uuid.UUID         // the fixed expense that each entry seems to pay, by key
	People     map[string]uuid.UUID         // who each entry seems to be of, or from, by key
	Shares     map[uuid.UUID][]budget.Share // of each recorded transaction
	Opening    *int64                       // what was owed when the open invoice started, if it is news
}

func (s *Store) Background(ctx context.Context, userID, accountID uuid.UUID, file statement.Statement) (Background, error) {
	b := Background{Known: map[string]bool{}, Categories: map[string]uuid.UUID{}, Fixed: map[string]uuid.UUID{},
		People: map[string]uuid.UUID{}, Shares: map[uuid.UUID][]budget.Share{}}
	keys, stores := make([]string, len(file.Items)), make([]string, len(file.Items))
	from, to := file.From, file.To
	for i, item := range file.Items {
		keys[i], stores[i] = item.Key, item.Store
		if item.Date.DaysUntil(from) > 0 {
			from = item.Date
		}
		if to.DaysUntil(item.Date) > 0 {
			to = item.Date
		}
	}
	err := s.as(ctx, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT key FROM import_entries WHERE user_id = $1 AND account_id = $2 AND key = ANY($3)`, userID, accountID, keys)
		if err != nil {
			return err
		}
		known, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, key := range known {
			b.Known[key] = true
		}

		rows, err = tx.Query(ctx, `
			SELECT t.id, t.date, t.amount_cents, t.description, t.store, t.kind, t.category_id, t.fixed_id, t.expected, t.installment, p.count, t.person_id, `+selectShares+`
			FROM transactions t LEFT JOIN plans p ON p.user_id = t.user_id AND p.id = t.plan_id
			WHERE t.user_id = $1 AND t.account_id = $2 AND (t.plan_id IS NOT NULL OR t.date BETWEEN $3 AND $4)
				AND NOT EXISTS (SELECT FROM import_entries e WHERE e.user_id = t.user_id AND e.transaction_id = t.id)
			ORDER BY t.date, t.id`, userID, accountID, from.AddDays(-7), to.AddDays(7))
		if err != nil {
			return err
		}
		b.Recorded, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (r statement.Recorded, err error) {
			var number, count *int
			var shares []budget.Share
			err = row.Scan(&r.ID, &r.Date, &r.AmountCents, &r.Description, &r.Store, &r.Kind, &r.CategoryID, &r.FixedID, &r.Expected, &number, &count, &r.PersonID, &shares)
			b.Shares[r.ID] = shares
			if number != nil {
				r.Installment = &statement.Installment{Number: *number, Count: *count}
			}
			return r, err
		})
		if err != nil {
			return err
		}

		if b.Opening, err = newOpening(ctx, tx, userID, accountID, file); err != nil {
			return err
		}
		g, err := newGuesser(ctx, tx, userID, from, stores)
		if err != nil {
			return err
		}
		people, err := findLastPeople(ctx, tx, userID, stores)
		if err != nil {
			return err
		}
		for _, item := range file.Items {
			if id := people.of(item); id != nil {
				b.People[item.Key] = *id
			}
		}
		invoice, isInvoice := budget.Invoice(file.From, file.To)
		for _, item := range file.Items {
			if b.Known[item.Key] || item.Kind != statement.Expense || item.Installment != nil {
				continue
			}
			cycle := g.main.Of(item.Date)
			if file.AccountKind == statement.CreditCard && isInvoice {
				cycle = invoice
			}
			if id := g.guess(item.Store, cycle); id != nil {
				b.Fixed[item.Key] = *id
			}
		}
		return nil
	})
	if err != nil {
		return b, err
	}
	categories, err := s.lastCategories(ctx, userID, stores)
	for _, c := range categories {
		b.Categories[c.Store] = c.CategoryID
	}
	return b, err
}

// newOpening only trusts the invoice that is still open: what the balance of a closed one means
// after it was paid is not known.
func newOpening(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID, file statement.Statement) (*int64, error) {
	opening := file.Opening()
	if _, isInvoice := budget.Invoice(file.From, file.To); opening == nil || file.AccountKind != statement.CreditCard || !isInvoice {
		return nil, nil
	}
	var news bool
	err := tx.QueryRow(ctx, `
		SELECT (now() AT TIME ZONE timezone)::date < $4 AND $5 IS DISTINCT FROM (
			SELECT opening_cents FROM imports WHERE user_id = $1 AND account_id = $2 AND date_from = $3 AND date_to = $4 AND opening_cents IS NOT NULL
			ORDER BY created_at DESC, id DESC LIMIT 1)
		FROM users WHERE id = $1`, userID, accountID, file.From, file.To, *opening).Scan(&news)
	if err != nil || !news {
		return nil, err
	}
	return opening, nil
}

// Import records a reviewed statement, all of it or nothing. Sending it again does nothing.
func (s *Store) Import(ctx context.Context, userID uuid.UUID, in ImportInput) (created bool, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, userID, in.AccountID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO imports (user_id, id, account_id, date_from, date_to, opening_cents) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (user_id, id) DO NOTHING`, userID, in.ID, in.AccountID, in.From, in.To, in.Opening)
		if err != nil {
			return err
		}
		if created = tag.RowsAffected() == 1; !created {
			return nil
		}
		cycle, err := learnInvoice(ctx, tx, userID, in)
		if err != nil {
			return err
		}
		shares := map[uuid.UUID][]budget.Share{}
		simple := &pgx.Batch{} // most of a statement goes in one trip to the database
		for _, item := range in.Items {
			if item.Action == ActionLink || (item.Action == ActionCreate && item.Installment != nil) {
				if err := importItem(ctx, tx, userID, in, item, cycle); err != nil {
					return err
				}
				continue
			}
			var id *uuid.UUID
			if item.Action == ActionCreate {
				id = new(uuid.NewV7())
				simple.Queue(insertItem, userID, in.AccountID, item.CategoryID, item.Date, item.AmountCents, item.Kind,
					item.Description, statement.Store(item.Description), nil, nil, id, cycle, item.FixedID, payer(item.Kind, item.PersonID))
				shares[*id] = item.Shares
			}
			simple.Queue(insertEntry, userID, in.AccountID, item.Key, in.ID, item.Action, id, nil)
		}
		if err := tx.SendBatch(ctx, simple).Close(); err != nil {
			return err
		}
		if err := addShares(ctx, tx, userID, shares); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE people p SET closed = false FROM import_entries e JOIN transactions t ON t.user_id = e.user_id AND t.id = e.transaction_id
			WHERE p.user_id = $1 AND e.user_id = $1 AND e.import_id = $2 AND t.person_id = p.id AND p.closed`, userID, in.ID); err != nil {
			return err
		}
		return placeInstallments(ctx, tx, userID, in.AccountID)
	})
	return created, known(err)
}

func lockAccount(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID) error {
	var found bool
	err := tx.QueryRow(ctx, `SELECT true FROM accounts WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, accountID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnknownAccount
	}
	return err
}

// importItem records what depends on something recorded before: a link or an instalment.
func importItem(ctx context.Context, tx pgx.Tx, userID uuid.UUID, in ImportInput, item ImportItem, cycle *date.Month) error {
	id := item.TransactionID
	var before []byte
	var err error
	if item.Action == ActionLink {
		before, err = linkItem(ctx, tx, userID, in, item, cycle)
	} else {
		id = new(uuid.NewV7())
		var plan uuid.UUID
		if plan, err = planFor(ctx, tx, userID, in, item); err == nil {
			_, err = tx.Exec(ctx, insertItem, userID, in.AccountID, item.CategoryID, item.Date, item.AmountCents, item.Kind,
				item.Description, statement.Store(item.Description), plan, item.Installment.Number, id, cycle, nil, nil)
		}
	}
	if err != nil {
		return err
	}
	if err := setShares(ctx, tx, userID, *id, item.Shares); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, insertEntry, userID, in.AccountID, item.Key, in.ID, item.Action, id, before)
	return err
}

const insertItem = `
	INSERT INTO transactions (user_id, account_id, category_id, date, amount_cents, kind, description, store, plan_id, installment, id, cycle, fixed_id, person_id)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`

const insertEntry = `
	INSERT INTO import_entries (user_id, account_id, key, import_id, action, transaction_id, before)
	VALUES ($1, $2, $3, $4, $5, $6, $7)`

// planFor finds the purchase that still misses this instalment, or starts a new one with the
// instalments to come. Two equal purchases are two plans, also when made at different times.
func planFor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, in ImportInput, item ImportItem) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT p.id FROM plans p
		WHERE p.user_id = $1 AND p.account_id = $2 AND p.store = $3 AND p.count = $4
			AND NOT EXISTS (SELECT FROM transactions t WHERE t.user_id = $1 AND t.plan_id = p.id AND t.installment = $5)
			AND EXISTS (SELECT FROM transactions t WHERE t.user_id = $1 AND t.plan_id = p.id AND abs(t.amount_cents - $6) <= $4
				AND abs((t.date + make_interval(months => $5 - t.installment))::date - $7::date) <= 45)
		ORDER BY p.created_at, p.id LIMIT 1`,
		userID, in.AccountID, statement.Store(item.Description), item.Installment.Count, item.Installment.Number, item.AmountCents, item.Date).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, err
	}
	return startPlan(ctx, tx, userID, in, item)
}

func startPlan(ctx context.Context, tx pgx.Tx, userID uuid.UUID, in ImportInput, item ImportItem) (id uuid.UUID, err error) {
	if err := tx.QueryRow(ctx, `
		INSERT INTO plans (user_id, account_id, import_id, description, store, count) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		userID, in.AccountID, in.ID, item.Description, statement.Store(item.Description), item.Installment.Count).Scan(&id); err != nil {
		return id, err
	}
	return id, installments{
		account: in.AccountID, category: item.CategoryID, description: item.Description,
		first: item.Installment.Number + 1, last: item.Installment.Count, date: item.Date.AddMonths(1), cents: item.AmountCents,
		shares: item.Shares, of: item.AmountCents,
	}.insert(ctx, tx, userID, id)
}

// linkItem takes the date and the amount from the bank, and keeps what the user wrote.
func linkItem(ctx context.Context, tx pgx.Tx, userID uuid.UUID, in ImportInput, item ImportItem, cycle *date.Month) (before []byte, err error) {
	var plan *uuid.UUID
	var shares []budget.Share
	var cents int64
	err = tx.QueryRow(ctx, `
		SELECT jsonb_build_object('date', date, 'amount_cents', amount_cents, 'kind', kind, 'store', store, 'category_id', category_id,
			'plan_id', plan_id, 'installment', installment, 'expected', expected,
			'cycle', cycle, 'fixed_id', fixed_id, 'person_id', person_id, 'shares', `+selectShares+`), plan_id, amount_cents, `+selectShares+`
		FROM transactions t WHERE user_id = $1 AND id = $2 AND account_id = $3 AND (amount_cents < 0) = ($4::bigint < 0) FOR UPDATE`,
		userID, item.TransactionID, in.AccountID, item.AmountCents).Scan(&before, &plan, &cents, &shares)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrStaleReview
	}
	if err != nil {
		return nil, err
	}
	fixed := item.FixedID
	if plan != nil || item.Installment != nil {
		fixed = nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE transactions SET date = $3, amount_cents = $4, store = $5, category_id = $6, kind = $7, cycle = $8, fixed_id = CASE WHEN goal_id IS NULL THEN $9::uuid END, person_id = $10, expected = false, updated_at = now()
		WHERE user_id = $1 AND id = $2`,
		userID, item.TransactionID, item.Date, item.AmountCents, statement.Store(item.Description), item.CategoryID, item.Kind, cycle, fixed, payer(item.Kind, item.PersonID)); err != nil {
		return nil, err
	}
	var rest *int64
	if plan != nil && item.Installment != nil && item.Installment.Number > 1 {
		if rest, err = followAmount(ctx, tx, userID, *plan, item.Installment.Number+1, item.AmountCents); err != nil {
			return nil, err
		}
	}
	if plan != nil && (rest != nil || !budget.SameShares(item.Shares, budget.Split(shares, cents, item.AmountCents))) {
		// It changed hands in the review, or a few cents, and the instalments to come go along.
		if err := followShares(ctx, tx, userID, *plan, item.Shares, item.AmountCents); err != nil {
			return nil, err
		}
		before = append(before[:len(before)-1], `, "followed": true}`...)
		if rest != nil {
			before = append(before[:len(before)-1], fmt.Sprintf(`, "rest_cents": %d}`, *rest)...)
		}
		return before, nil
	}
	if item.Installment == nil || plan != nil {
		return before, nil
	}
	// It was written down as a single purchase, and the bank says that it has instalments.
	started, err := startPlan(ctx, tx, userID, in, item)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE transactions SET plan_id = $3, installment = $4 WHERE user_id = $1 AND id = $2`,
		userID, item.TransactionID, started, item.Installment.Number); err != nil {
		return nil, err
	}
	// The goal that would pay it pays all of them.
	_, err = tx.Exec(ctx, `
		UPDATE plans SET goal_id = (SELECT goal_id FROM transactions WHERE user_id = $1 AND id = $3) WHERE user_id = $1 AND id = $2`,
		userID, started, item.TransactionID)
	return before, err
}

// followAmount gives another amount to the instalments still expected, from a number on, and
// returns the one that they had. They were expected to be like the first, which has the cents left
// over from the division and sometimes more. It returns nil when there is nothing to change.
func followAmount(ctx context.Context, tx pgx.Tx, userID, plan uuid.UUID, from int, cents int64) (was *int64, err error) {
	rows, err := tx.Query(ctx, `
		SELECT id, amount_cents, `+selectShares+` FROM transactions t
		WHERE user_id = $1 AND plan_id = $2 AND expected AND installment >= $3 AND amount_cents <> $4 ORDER BY installment`, userID, plan, from, cents)
	if err != nil {
		return nil, err
	}
	type expected struct {
		ID     uuid.UUID
		Cents  int64
		Shares []budget.Share
	}
	rest, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expected])
	if err != nil {
		return nil, err
	}
	for _, t := range rest {
		if _, err := tx.Exec(ctx, `UPDATE transactions SET amount_cents = $3, updated_at = now() WHERE user_id = $1 AND id = $2`, userID, t.ID, cents); err != nil {
			return nil, err
		}
		if len(t.Shares) > 0 {
			if err := setShares(ctx, tx, userID, t.ID, budget.Split(t.Shares, t.Cents, cents)); err != nil {
				return nil, err
			}
		}
		was = &rest[0].Cents
	}
	return was, nil
}

func (s *Store) Imports(ctx context.Context, userID uuid.UUID) ([]Import, error) {
	return list[Import](ctx, s, userID, `
		SELECT i.id, i.account_id, i.date_from, i.date_to, i.created_at,
			count(*) FILTER (WHERE e.action = 'create'), count(*) FILTER (WHERE e.action = 'link'), count(*) FILTER (WHERE e.action = 'ignore'),
			NOT EXISTS (SELECT FROM imports later WHERE later.user_id = i.user_id AND later.account_id = i.account_id
				AND (later.created_at, later.id) > (i.created_at, i.id))
		FROM imports i LEFT JOIN import_entries e ON e.user_id = i.user_id AND e.import_id = i.id
		WHERE i.user_id = $1 GROUP BY i.user_id, i.id ORDER BY i.created_at DESC, i.id LIMIT 50`)
}

// UndoImport puts everything back as it was before the import. Later imports may have confirmed
// instalments that this one created, so they have to be undone first.
func (s *Store) UndoImport(ctx context.Context, userID, id uuid.UUID) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		var account uuid.UUID
		var was *learned
		err := tx.QueryRow(ctx, `SELECT account_id, learned FROM imports WHERE user_id = $1 AND id = $2`, userID, id).Scan(&account, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := lockAccount(ctx, tx, userID, account); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT transaction_id FROM import_entries WHERE user_id = $1 AND import_id = $2 AND transaction_id IS NOT NULL AND before->'followed' IS NOT NULL`, userID, id)
		if err != nil {
			return err
		}
		followed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		var later bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT FROM imports later JOIN imports i ON i.user_id = later.user_id AND i.account_id = later.account_id
				WHERE i.user_id = $1 AND i.id = $2 AND (later.created_at, later.id) > (i.created_at, i.id))`, userID, id).Scan(&later); err != nil {
			return err
		}
		if later {
			return ErrNotLatest
		}
		for _, sql := range []string{`
			UPDATE transactions t SET amount_cents = (e.before->>'rest_cents')::bigint, updated_at = now()
			FROM import_entries e JOIN transactions l ON l.user_id = $1 AND l.id = e.transaction_id
			WHERE t.user_id = $1 AND e.user_id = $1 AND e.import_id = $2 AND e.before->'rest_cents' IS NOT NULL
				AND t.plan_id = l.plan_id AND t.expected AND t.installment > l.installment`, `
			UPDATE transactions t SET
				date = (e.before->>'date')::date, amount_cents = (e.before->>'amount_cents')::bigint, store = e.before->>'store',
				kind = CASE WHEN e.before->>'kind' = 'repayment' AND w.id IS NULL THEN 'income' ELSE e.before->>'kind' END, person_id = w.id,
				category_id = (SELECT c.id FROM categories c WHERE c.user_id = $1 AND c.id = (e.before->>'category_id')::uuid),
				plan_id = (e.before->>'plan_id')::uuid, installment = (e.before->>'installment')::smallint,
				cycle = (e.before->>'cycle')::date,
				fixed_id = (SELECT f.id FROM fixed_expenses f WHERE f.user_id = $1 AND f.id = (e.before->>'fixed_id')::uuid),
				expected = (e.before->>'expected')::boolean, updated_at = now()
			FROM import_entries e LEFT JOIN people w ON w.user_id = $1 AND w.id = (e.before->>'person_id')::uuid
			WHERE t.user_id = $1 AND e.user_id = $1 AND e.import_id = $2 AND e.action = 'link' AND e.transaction_id = t.id`, `
			DELETE FROM shares s USING import_entries e
			WHERE s.user_id = $1 AND e.user_id = $1 AND e.import_id = $2 AND e.action = 'link' AND e.transaction_id = s.transaction_id
				AND NOT coalesce(e.before->'shares', '[]') @> jsonb_build_array(jsonb_build_object('person_id', s.person_id))`, `
			INSERT INTO shares (user_id, transaction_id, person_id, amount_cents)
			SELECT $1, t.id, w.id, (part->>'amount_cents')::bigint
			FROM import_entries e
			JOIN transactions t ON t.user_id = $1 AND t.id = e.transaction_id
			CROSS JOIN jsonb_array_elements(coalesce(e.before->'shares', '[]')) part
			JOIN people w ON w.user_id = $1 AND w.id = (part->>'person_id')::uuid
			WHERE e.user_id = $1 AND e.import_id = $2 AND e.action = 'link'
			ON CONFLICT (user_id, transaction_id, person_id) DO UPDATE SET amount_cents = excluded.amount_cents`, `
			DELETE FROM transactions t USING import_entries e
			WHERE t.user_id = $1 AND e.user_id = $1 AND e.import_id = $2 AND e.action = 'create' AND e.transaction_id = t.id`,
			`DELETE FROM plans WHERE user_id = $1 AND import_id = $2`,
			`DELETE FROM imports WHERE user_id = $1 AND id = $2`,
		} {
			if _, err := tx.Exec(ctx, sql, userID, id); err != nil {
				return err
			}
		}
		for _, id := range followed {
			t, err := transaction(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			if t.Installment != nil {
				if err := followShares(ctx, tx, userID, t.Installment.PlanID, t.Shares, t.AmountCents); err != nil {
					return err
				}
			}
		}
		if err := forget(ctx, tx, userID, account, was); err != nil {
			return err
		}
		// The calendar may be another by now, so the instalments to come find their invoices again.
		if _, err := tx.Exec(ctx, `UPDATE transactions SET cycle = NULL WHERE user_id = $1 AND account_id = $2 AND expected`, userID, account); err != nil {
			return err
		}
		return placeInstallments(ctx, tx, userID, account)
	})
}
