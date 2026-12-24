package store

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

var (
	ErrUnknownPerson = errors.New("unknown person")
	ErrPersonInUse   = errors.New("the tab has entries")
	ErrTabOpen       = errors.New("the person still owes something")
)

// Person is someone with a tab.
type Person struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Color  int       `json:"color"` // of the paper, from 0 to 2
	Closed bool      `json:"closed"`
	budget.Balance
	Link *Link `json:"link"` // null when only the user sees the tab
}

// Tab is everything that a person consumed and paid until the current cycle, newest first.
type Tab struct {
	Person Person    `json:"person"`
	Items  []TabItem `json:"items"`
	seen   seenTab   // by the person, when it is linked
}

type TabItem struct {
	TransactionID uuid.UUID    `json:"transaction_id"`
	Date          date.Date    `json:"date"`
	Description   string       `json:"description"`
	Installment   *Installment `json:"installment"`
	AmountCents   int64        `json:"amount_cents"` // negative when it was paid or refunded
	Payment       bool         `json:"payment"`
	added         time.Time    // to the tab
	debt          budget.Debt
	closes        date.Date // the invoice that has it
	hidden        bool      // how much it is, from the person
}

func (s *Store) People(ctx context.Context, userID uuid.UUID, today date.Date) (people []Person, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		tabs, err := tabs(ctx, tx, userID, nil, today)
		people = make([]Person, len(tabs))
		for i, t := range tabs {
			people[i] = t.Person
		}
		return err
	})
	return people, err
}

func (s *Store) Tab(ctx context.Context, userID, id uuid.UUID, today date.Date) (tab Tab, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		tab, err = oneTab(ctx, tx, userID, id, today)
		return err
	})
	return tab, err
}

func oneTab(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID, today date.Date) (Tab, error) {
	found, err := tabs(ctx, tx, userID, &id, today)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Tab{}, err
	}
	return found[0], nil
}

// tabs reads all of them, or one.
func tabs(ctx context.Context, tx pgx.Tx, userID uuid.UUID, id *uuid.UUID, today date.Date) ([]Tab, error) {
	n, err := calendars(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, name, color, closed FROM people WHERE user_id = $1 AND ($2::uuid IS NULL OR id = $2) ORDER BY created_at, id`, userID, id)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t Tab, err error) {
		t.Items = []TabItem{}
		return t, row.Scan(&t.Person.ID, &t.Person.Name, &t.Person.Color, &t.Person.Closed)
	})
	if err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `
		SELECT x.person_id, x.owed, t.kind = 'repayment', t.id, t.account_id, t.cycle, t.date, t.description, t.plan_id, t.installment, p.count, x.added_at
		FROM (
			SELECT s.person_id, s.transaction_id, s.added_at, CASE WHEN t.amount_cents < 0 THEN s.amount_cents ELSE -s.amount_cents END AS owed
			FROM shares s JOIN transactions t ON t.user_id = s.user_id AND t.id = s.transaction_id WHERE s.user_id = $1
			UNION ALL
			SELECT person_id, id, created_at, -amount_cents FROM transactions WHERE user_id = $1 AND person_id IS NOT NULL
		) x
		JOIN transactions t ON t.user_id = $1 AND t.id = x.transaction_id
		LEFT JOIN plans p ON p.user_id = $1 AND p.id = t.plan_id
		WHERE $2::uuid IS NULL OR x.person_id = $2
		ORDER BY t.date DESC, t.created_at DESC, t.id`, userID, id)
	if err != nil {
		return nil, err
	}
	current := n.main.Of(today)
	debts, items := map[uuid.UUID][]budget.Debt{}, map[uuid.UUID][]TabItem{}
	var d budget.Debt
	var account uuid.UUID
	var item TabItem
	var cycle *date.Month
	var plan *uuid.UUID
	var number, count *int
	if _, err := pgx.ForEachRow(rows, []any{&d.PersonID, &d.AmountCents, &d.Payment, &item.TransactionID, &account, &cycle, &item.Date, &item.Description, &plan, &number, &count, &item.added}, func() error {
		d.Cycle = n.cycleOf(cycle, account, item.Date)
		d.Due = n.calendarOf(account).Due(d.Cycle)
		debts[d.PersonID] = append(debts[d.PersonID], d)
		if !d.Payment && current.Before(d.Cycle) {
			return nil
		}
		item.AmountCents, item.Payment, item.Installment = d.AmountCents, d.Payment, nil
		item.debt, item.closes = d, n.calendarOf(account).Closes(d.Cycle)
		if plan != nil {
			item.Installment = &Installment{PlanID: *plan, Number: *number, Count: *count}
		}
		items[d.PersonID] = append(items[d.PersonID], item)
		return nil
	}); err != nil {
		return nil, err
	}
	for i := range all {
		id := all[i].Person.ID
		p := &all[i].Person
		p.Balance = budget.Owe(debts[id], current, today)
		p.Closed = p.Closed && !p.Owes() // the payment that settled it may have been deleted
		all[i].Items = append(all[i].Items, items[id]...)
	}
	return all, links(ctx, tx, userID, all, n.main, today)
}

func (s *Store) CreatePerson(ctx context.Context, userID uuid.UUID, name string, today date.Date) (p Person, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO people (user_id, name, color) SELECT $1, $2, count(*) % 3 FROM people WHERE user_id = $1 RETURNING id`, userID, name).Scan(&id); err != nil {
			return err
		}
		tab, err := oneTab(ctx, tx, userID, id, today)
		p = tab.Person
		return err
	})
	return p, known(err)
}

// UpdatePerson renames, closes or opens the tab again. A closed one keeps its history.
func (s *Store) UpdatePerson(ctx context.Context, userID, id uuid.UUID, name string, closed bool, today date.Date) (p Person, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		// Locks it, so that nothing enters the tab while it closes.
		if _, err := tx.Exec(ctx, `SELECT FROM people WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id); err != nil {
			return err
		}
		tab, err := oneTab(ctx, tx, userID, id, today)
		if err != nil {
			return err
		}
		p = tab.Person
		if closed && !p.Closed && p.Owes() {
			return ErrTabOpen
		}
		p.Name, p.Closed = name, closed
		_, err = tx.Exec(ctx, `UPDATE people SET name = $3, closed = $4 WHERE user_id = $1 AND id = $2`, userID, id, name, closed)
		return err
	})
	return p, known(err)
}

// DeletePerson is only for a tab without entries, since the others explain past cycles.
func (s *Store) DeletePerson(ctx context.Context, userID, id uuid.UUID) error {
	err := s.delete(ctx, userID, `DELETE FROM people WHERE user_id = $1 AND id = $2`, id)
	if errors.Is(err, ErrUnknownPerson) { // the reference that failed is the one to this person
		return ErrPersonInUse
	}
	return err
}

// setShares replaces the parts of other people, and opens their tabs again.
func setShares(ctx context.Context, tx pgx.Tx, userID, transactionID uuid.UUID, shares []budget.Share) error {
	return addShares(ctx, tx, userID, map[uuid.UUID][]budget.Share{transactionID: shares})
}

// addShares keeps the ones that exist, which know when they entered the tab.
func addShares(ctx context.Context, tx pgx.Tx, userID uuid.UUID, all map[uuid.UUID][]budget.Share) error {
	batch := &pgx.Batch{}
	people := map[uuid.UUID]bool{}
	for id, shares := range all {
		in := make([]uuid.UUID, len(shares))
		for i, s := range shares {
			in[i] = s.PersonID
		}
		batch.Queue(`DELETE FROM shares WHERE user_id = $1 AND transaction_id = $2 AND person_id <> ALL($3)`, userID, id, in)
		for _, s := range shares {
			people[s.PersonID] = true
			batch.Queue(`INSERT INTO shares (user_id, transaction_id, person_id, amount_cents) VALUES ($1, $2, $3, $4)
				ON CONFLICT (user_id, transaction_id, person_id) DO UPDATE SET amount_cents = $4`, userID, id, s.PersonID, s.AmountCents)
		}
	}
	for id := range people {
		batch.Queue(reopen, userID, id)
	}
	return tx.SendBatch(ctx, batch).Close()
}

const reopen = `UPDATE people SET closed = false WHERE user_id = $1 AND id = $2 AND closed`

// payer is the person who a repayment came from.
func payer(kind string, person *uuid.UUID) *uuid.UUID {
	if kind != statement.Repayment {
		return nil
	}
	return person
}

// lastPeople are the ones that the user last chose for each store.
type lastPeople struct{ shared, paid map[string]uuid.UUID }

func (l lastPeople) of(item statement.Item) *uuid.UUID {
	from := l.shared
	if item.Kind == statement.Income {
		from = l.paid
	} else if item.Kind != statement.Expense {
		return nil
	}
	if id, ok := from[item.Store]; ok {
		return &id
	}
	return nil
}

func findLastPeople(ctx context.Context, tx pgx.Tx, userID uuid.UUID, stores []string) (lastPeople, error) {
	last := lastPeople{map[string]uuid.UUID{}, map[string]uuid.UUID{}}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (t.store, t.person_id IS NULL) t.store, p.id, t.person_id IS NOT NULL
		FROM transactions t
		LEFT JOIN shares s ON s.user_id = $1 AND s.transaction_id = t.id
		JOIN people p ON p.user_id = $1 AND p.id = coalesce(t.person_id, s.person_id) AND NOT p.closed
		WHERE t.user_id = $1 AND t.store = ANY($2) AND t.store <> ''
		ORDER BY t.store, t.person_id IS NULL, t.updated_at DESC, t.id, s.amount_cents DESC, p.id`, userID, stores)
	if err != nil {
		return last, err
	}
	var store string
	var person uuid.UUID
	var paid bool
	_, err = pgx.ForEachRow(rows, []any{&store, &person, &paid}, func() error {
		if paid {
			last.paid[store] = person
		} else {
			last.shared[store] = person
		}
		return nil
	})
	return last, err
}

// followShares gives the same proportions to the instalments still expected of a purchase.
func followShares(ctx context.Context, tx pgx.Tx, userID, planID uuid.UUID, shares []budget.Share, of int64) error {
	rows, err := tx.Query(ctx, `SELECT id, amount_cents FROM transactions WHERE user_id = $1 AND plan_id = $2 AND expected`, userID, planID)
	if err != nil {
		return err
	}
	type expected struct {
		ID    uuid.UUID
		Cents int64
	}
	rest, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expected])
	if err != nil {
		return err
	}
	all := map[uuid.UUID][]budget.Share{}
	for _, t := range rest {
		all[t.ID] = budget.Split(shares, of, t.Cents)
	}
	return addShares(ctx, tx, userID, all)
}
