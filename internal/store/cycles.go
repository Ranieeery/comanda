package store

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

var (
	ErrUnknownFixed = errors.New("unknown fixed expense")
	ErrNotACard     = errors.New("only a credit card has a due day and a limit")
	ErrBadClosing   = errors.New("the closing does not fit between the ones around it")
)

// Cycle answers what the home screen asks.
type Cycle struct {
	ID       date.Month       `json:"id"`
	From     date.Date        `json:"from"`
	To       date.Date        `json:"to"`
	Closes   date.Date        `json:"closes"`
	Current  bool             `json:"current"`
	ByCard   bool             `json:"by_card"` // false while the cycles are the months of the calendar
	DaysLeft int              `json:"days_left"`
	Plan     *budget.Plan     `json:"plan"` // null until the user says the income
	Totals   budget.Totals    `json:"totals"`
	Left     int64            `json:"left_cents"`
	Fixed    []budget.Fixed   `json:"fixed"`
	Cards    []budget.Card    `json:"cards"`
	Invoices []budget.Bill    `json:"invoices"`
	Outflows []budget.Outflow `json:"outflows"`
}

// PastCycle is the result of a cycle that ended.
type PastCycle struct {
	ID    date.Month    `json:"id"`
	From  date.Date     `json:"from"`
	To    date.Date     `json:"to"`
	Plan  budget.Plan   `json:"plan"`
	Total budget.Totals `json:"totals"`
	Left  int64         `json:"left_cents"`
	Saved int64         `json:"saved_cents"` // what was really saved: the plan plus what was left
}

// snapshot has everything that the budget depends on.
type snapshot struct {
	accounts  []Account
	main      budget.Calendar // of the oldest card with a due day
	calendars map[uuid.UUID]budget.Calendar
	plans     []since[budget.Plan]
	fixed     []budget.Fixed
	amounts   map[uuid.UUID][]since[int64]
	entries   []budget.Entry
	openings  map[uuid.UUID]map[date.Month]int64 // what was owed when each invoice opened, by card
	owed      map[date.Month]int64               // in the tabs of others that the user counts
}

// since is a value that counts from a cycle on.
type since[T any] struct {
	From  date.Month
	Value T
}

func at[T any](history []since[T], cycle date.Month) (value T, ok bool) {
	for _, h := range history { // oldest first
		if !cycle.Before(h.From) {
			value, ok = h.Value, true
		}
	}
	return value, ok
}

func (n *snapshot) calendarOf(account uuid.UUID) budget.Calendar {
	if c, ok := n.calendars[account]; ok {
		return c
	}
	return n.main
}

func (n *snapshot) fixedIn(cycle date.Month) []budget.Fixed {
	list := slices.Clone(n.fixed)
	for i := range list {
		list[i].AmountCents, _ = at(n.amounts[list[i].ID], cycle)
	}
	return list
}

func (n *snapshot) sum(cycle date.Month) (budget.Totals, []budget.Fixed) {
	totals, fixed := budget.Sum(n.entries, cycle, n.main, n.fixedIn(cycle))
	totals.Tabs = n.owed[cycle]
	return totals, fixed
}

func calendars(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (n snapshot, err error) {
	n.calendars, n.amounts = map[uuid.UUID]budget.Calendar{}, map[uuid.UUID][]since[int64]{}
	rows, err := tx.Query(ctx, selectAccounts, userID)
	if err != nil {
		return n, err
	}
	if n.accounts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Account]); err != nil {
		return n, err
	}
	for _, a := range n.accounts {
		if a.DueDay != nil {
			n.calendars[a.ID] = budget.Calendar{DueDay: *a.DueDay, Known: map[date.Month]date.Date{}}
		}
	}
	rows, err = tx.Query(ctx, `SELECT account_id, cycle, closes_on FROM closings WHERE user_id = $1`, userID)
	if err != nil {
		return n, err
	}
	var account uuid.UUID
	var cycle date.Month
	var closes date.Date
	if _, err = pgx.ForEachRow(rows, []any{&account, &cycle, &closes}, func() error {
		if c, ok := n.calendars[account]; ok {
			c.Known[cycle] = closes
		}
		return nil
	}); err != nil {
		return n, err
	}
	for _, a := range n.accounts {
		if c, ok := n.calendars[a.ID]; ok {
			n.main = c
			break
		}
	}
	return n, nil
}

// load reads the entries from a cycle on, or from the current one of the day given.
func load(ctx context.Context, tx pgx.Tx, userID uuid.UUID, from func(*snapshot) date.Month) (*snapshot, error) {
	n, err := calendars(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT from_cycle, income_cents, save_cents FROM budgets WHERE user_id = $1 ORDER BY from_cycle`, userID)
	if err != nil {
		return nil, err
	}
	var month date.Month
	var plan budget.Plan
	if _, err = pgx.ForEachRow(rows, []any{&month, &plan.IncomeCents, &plan.SaveCents}, func() error {
		n.plans = append(n.plans, since[budget.Plan]{month, plan})
		return nil
	}); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `
		SELECT f.id, f.name, f.estimated, f.day, f.account_id, f.category_id, a.from_cycle, a.amount_cents
		FROM fixed_expenses f JOIN fixed_amounts a ON a.user_id = f.user_id AND a.fixed_id = f.id
		WHERE f.user_id = $1 ORDER BY f.day, f.created_at, f.id, a.from_cycle`, userID)
	if err != nil {
		return nil, err
	}
	var f budget.Fixed
	var cents int64
	if _, err = pgx.ForEachRow(rows, []any{&f.ID, &f.Name, &f.Estimated, &f.Day, &f.AccountID, &f.CategoryID, &month, &cents}, func() error {
		if len(n.amounts[f.ID]) == 0 {
			n.fixed = append(n.fixed, f)
		}
		n.amounts[f.ID] = append(n.amounts[f.ID], since[int64]{month, cents})
		return nil
	}); err != nil {
		return nil, err
	}

	n.openings = map[uuid.UUID]map[date.Month]int64{}
	rows, err = tx.Query(ctx, `
		SELECT account_id, date_to, opening_cents FROM imports WHERE user_id = $1 AND opening_cents IS NOT NULL ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	var card uuid.UUID
	var to date.Date
	if _, err = pgx.ForEachRow(rows, []any{&card, &to, &cents}, func() error {
		if n.openings[card] == nil {
			n.openings[card] = map[date.Month]int64{}
		}
		n.openings[card][n.calendarOf(card).Of(to.AddDays(-1))] = cents // the last one is right
		return nil
	}); err != nil {
		return nil, err
	}

	first := from(&n)
	rows, err = tx.Query(ctx, `
		SELECT cycle, date, amount_cents, kind, account_id, description, plan_id IS NOT NULL, expected, fixed_id,
			coalesce(goal_id, (SELECT goal_id FROM plans p WHERE p.user_id = $1 AND p.id = t.plan_id)) IS NOT NULL,
			coalesce((SELECT sum(amount_cents) FROM shares s WHERE s.user_id = $1 AND s.transaction_id = t.id), 0)::bigint
		FROM transactions t WHERE user_id = $1 AND (cycle >= $2 OR (cycle IS NULL AND date >= $3))
		ORDER BY date, id`, userID, first, first.First().AddDays(-75)) // more than any cycle of that name can start before it
	if err != nil {
		return nil, err
	}
	n.entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (e budget.Entry, err error) {
		var cycle *date.Month
		err = row.Scan(&cycle, &e.Date, &e.AmountCents, &e.Kind, &e.AccountID, &e.Description, &e.Installment, &e.Expected, &e.FixedID, &e.FromGoal, &e.SharedCents)
		e.Cycle = n.cycleOf(cycle, e.AccountID, e.Date)
		return e, err
	})
	if err != nil {
		return nil, err
	}

	n.owed = map[date.Month]int64{}
	rows, err = tx.Query(ctx, `
		SELECT date, amount_cents FROM linked_debts($2)
		UNION ALL SELECT date, amount_cents FROM kept_debts WHERE user_id = $1 AND date >= $2`, userID, first.First().AddDays(-75))
	if err != nil {
		return nil, err
	}
	var day date.Date
	_, err = pgx.ForEachRow(rows, []any{&day, &cents}, func() error {
		n.owed[n.main.Of(day)] += cents
		return nil
	})
	return &n, err
}

// cycleOf follows the invoice in which the bank put the transaction, and otherwise its date.
func (n *snapshot) cycleOf(given *date.Month, account uuid.UUID, day date.Date) date.Month {
	if given != nil {
		return *given
	}
	return n.calendarOf(account).Of(day)
}

// Cycle describes the one that has the day, or another one by its ID.
func (s *Store) Cycle(ctx context.Context, userID uuid.UUID, today date.Date, id *date.Month) (c Cycle, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var current date.Month
		n, err := load(ctx, tx, userID, func(n *snapshot) date.Month {
			current = n.main.Of(today)
			if c.ID = current; id != nil {
				c.ID = *id
			}
			if c.ID.Before(current) {
				return c.ID
			}
			return current.Add(-2) // the closed invoice, also of a card with another due day
		})
		if err != nil {
			return err
		}
		c.From, c.To, c.Closes = n.main.From(c.ID), n.main.To(c.ID), n.main.Closes(c.ID)
		c.Current, c.ByCard = c.ID == current, n.main.DueDay != 0
		c.Cards, c.Invoices, c.Outflows = []budget.Card{}, []budget.Bill{}, []budget.Outflow{}
		c.Totals, c.Fixed = n.sum(c.ID)
		if plan, ok := at(n.plans, c.ID); ok {
			c.Plan, c.Left = &plan, plan.Left(c.Totals)
		}
		for _, a := range n.accounts {
			if a.Kind == statement.CreditCard && !current.Before(c.ID) {
				c.Invoices = append(c.Invoices, budget.BillOf(n.entries, a.ID, n.calendarOf(a.ID), c.ID, n.openings[a.ID], today))
			}
		}
		if !c.Current {
			return nil
		}
		c.DaysLeft = today.DaysUntil(c.To) + 1
		for _, a := range n.accounts {
			if a.Kind != statement.CreditCard {
				continue
			}
			card := budget.Card{AccountID: a.ID, Name: a.Name, LimitCents: a.LimitCents}
			card.Use(n.entries, n.calendarOf(a.ID), n.openings[a.ID], today)
			c.Cards = append(c.Cards, card)
			if _, ok := n.calendars[a.ID]; !ok {
				n.calendars[a.ID] = n.main
			}
		}
		_, next := n.sum(c.ID.Add(1))
		c.Outflows = budget.Outflows(n.entries, c.Cards, n.calendars, n.main, [2][]budget.Fixed{c.Fixed, next}, today)
		return nil
	})
	return c, err
}

// PastCycles are the ones that ended since the user said the income, newest first.
func (s *Store) PastCycles(ctx context.Context, userID uuid.UUID, today date.Date) ([]PastCycle, error) {
	past := []PastCycle{}
	err := s.as(ctx, userID, func(tx pgx.Tx) error {
		n, current, err := loadPast(ctx, tx, userID, today)
		if err == nil {
			past = append(past, n.past(current)...)
		}
		return err
	})
	return past, err
}

// loadPast reads what happened since the user said the income.
func loadPast(ctx context.Context, tx pgx.Tx, userID uuid.UUID, today date.Date) (n *snapshot, current date.Month, err error) {
	n, err = load(ctx, tx, userID, func(n *snapshot) date.Month {
		current = n.main.Of(today)
		if len(n.plans) == 0 {
			return current
		}
		return n.plans[0].From
	})
	return n, current, err
}

func (n *snapshot) past(current date.Month) (past []PastCycle) {
	if len(n.plans) == 0 {
		return nil
	}
	for id := current.Add(-1); !id.Before(n.plans[0].From); id = id.Add(-1) {
		plan, _ := at(n.plans, id)
		totals, _ := n.sum(id)
		left := plan.Left(totals)
		past = append(past, PastCycle{
			ID: id, From: n.main.From(id), To: n.main.To(id), Plan: plan, Total: totals, Left: left, Saved: plan.SaveCents + left,
		})
	}
	return past
}

// TransactionsOfCycle lists what counts in a cycle, which may include some days before it.
func (s *Store) TransactionsOfCycle(ctx context.Context, userID uuid.UUID, cycle date.Month) (all []Transaction, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectTransactions+`AND (t.cycle = $2 OR (t.cycle IS NULL AND t.date BETWEEN $3 AND $4))
			ORDER BY t.date DESC, t.created_at DESC, t.id`,
			userID, cycle, cycle.First().AddDays(-75), cycle.First().AddDays(31))
		if err != nil {
			return err
		}
		all, err = pgx.CollectRows(rows, scanTransaction)
		all = slices.DeleteFunc(all, func(t Transaction) bool { return n.cycleOf(t.cycle, t.AccountID, t.Date) != cycle })
		return err
	})
	return all, err
}

// SetPlan changes the income and what to save, from a cycle on.
func (s *Store) SetPlan(ctx context.Context, userID uuid.UUID, from date.Month, plan budget.Plan) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO budgets (user_id, from_cycle, income_cents, save_cents) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, from_cycle) DO UPDATE SET income_cents = $3, save_cents = $4`,
			userID, from, plan.IncomeCents, plan.SaveCents)
		return err
	})
}

// SetClosing corrects when a cycle ends.
func (s *Store) SetClosing(ctx context.Context, userID uuid.UUID, cycle date.Month, closes date.Date) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		for _, a := range n.accounts {
			c, ok := n.calendars[a.ID]
			if !ok {
				continue
			}
			const shortest = 15 // days
			if c.From(cycle).DaysUntil(closes) < shortest || closes.DaysUntil(c.Closes(cycle.Add(1))) < shortest {
				return ErrBadClosing
			}
			return knownClosing(ctx, tx, userID, a.ID, cycle, closes, true)
		}
		return ErrBadClosing // the cycles are the months of the calendar
	})
}

func knownClosing(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID, cycle date.Month, closes date.Date, replace bool) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO closings (user_id, account_id, cycle, closes_on) VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, account_id, cycle) DO UPDATE SET closes_on = $4 WHERE $5`, userID, accountID, cycle, closes, replace)
	return err
}

// SetCard changes the due day and the limit of a card.
func (s *Store) SetCard(ctx context.Context, userID, id uuid.UUID, dueDay *int, limit *int64) (account Account, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var kind string
		err := tx.QueryRow(ctx, `SELECT kind FROM accounts WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if kind != statement.CreditCard {
			return ErrNotACard
		}
		if err := setDueDay(ctx, tx, userID, id, dueDay, nil); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET limit_cents = $3 WHERE user_id = $1 AND id = $2`, userID, id, limit); err != nil {
			return err
		}
		n, err := calendars(ctx, tx, userID)
		for _, a := range n.accounts {
			if a.ID == id {
				account = a
			}
		}
		return err
	})
	return account, known(err)
}

// setDueDay keeps the closings of the past, which followed the old day, and moves what the user
// planned to the cycles of the new calendar. A statement also corrects the closings, before that.
func setDueDay(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID, dueDay *int, correct func() error) error {
	before, err := calendars(ctx, tx, userID)
	if err != nil {
		return err
	}
	_, had := before.calendars[id]
	old := before.calendarOf(id)
	if had == (dueDay != nil) && (!had || old.DueDay == *dueDay) {
		return placeInstallments(ctx, tx, userID, id)
	}
	var first *date.Date
	var now date.Date
	if err := tx.QueryRow(ctx, `
		SELECT (now() AT TIME ZONE timezone)::date, (SELECT min(date) FROM transactions WHERE user_id = $1)
		FROM users WHERE id = $1`, userID).Scan(&now, &first); err != nil {
		return err
	}
	if had && first != nil {
		for cycle := old.Of(*first).Add(-1); cycle.Before(old.Of(now)); cycle = cycle.Add(1) {
			if err := knownClosing(ctx, tx, userID, id, cycle, old.Closes(cycle), false); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE accounts SET due_day = $3 WHERE user_id = $1 AND id = $2`, userID, id, dueDay); err != nil {
		return err
	}
	after, err := calendars(ctx, tx, userID)
	if err != nil {
		return err
	}
	if shift := budget.Shift(old, after.calendarOf(id), now); shift != 0 {
		for _, sql := range []string{ // through distant names, because each row takes the name of another
			`UPDATE closings SET cycle = cycle + interval '1200 months' WHERE user_id = $1 AND account_id = $2 AND $3::int <> 0`,
			`UPDATE closings SET cycle = cycle + make_interval(months => $3::int - 1200) WHERE user_id = $1 AND account_id = $2`,
			`UPDATE transactions SET cycle = cycle + make_interval(months => $3::int) WHERE user_id = $1 AND account_id = $2 AND cycle IS NOT NULL`,
		} {
			if _, err := tx.Exec(ctx, sql, userID, id, shift); err != nil {
				return err
			}
		}
	}
	if correct != nil {
		if err := correct(); err != nil {
			return err
		}
	}
	if after, err = calendars(ctx, tx, userID); err != nil {
		return err
	}
	if err := movePlans(ctx, tx, userID, before.main, after.main, now); err != nil {
		return err
	}
	return placeInstallments(ctx, tx, userID, id)
}

// movePlans gives the amounts that count from a cycle on to the cycle of the new calendar that
// has most of its days. What counts by now keeps counting in the current cycle.
func movePlans(ctx context.Context, tx pgx.Tx, userID uuid.UUID, from, to budget.Calendar, now date.Date) error {
	if from.DueDay == to.DueDay {
		return nil
	}
	target := func(cycle date.Month) date.Month {
		start := from.From(cycle)
		if middle := start.AddDays(14); now.Before(start) || !now.Before(middle) {
			return to.Of(middle)
		}
		return to.Of(now)
	}
	for _, table := range []struct{ read, remove, move string }{
		{`SELECT '00000000-0000-0000-0000-000000000000'::uuid, from_cycle FROM budgets WHERE user_id = $1 ORDER BY 2`,
			`DELETE FROM budgets WHERE user_id = $1 AND $2::uuid IS NOT NULL AND from_cycle = $3`,
			`UPDATE budgets SET from_cycle = $4 WHERE user_id = $1 AND $2::uuid IS NOT NULL AND from_cycle = $3`},
		{`SELECT fixed_id, from_cycle FROM fixed_amounts WHERE user_id = $1 ORDER BY fixed_id, from_cycle`,
			`DELETE FROM fixed_amounts WHERE user_id = $1 AND fixed_id = $2 AND from_cycle = $3`,
			`UPDATE fixed_amounts SET from_cycle = $4 WHERE user_id = $1 AND fixed_id = $2 AND from_cycle = $3`},
	} {
		type row struct {
			ID   uuid.UUID
			From date.Month
		}
		rows, err := tx.Query(ctx, table.read, userID)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
		if err != nil {
			return err
		}
		// The new names are in the same order as the old ones, but two may become one. Moving
		// backwards or forwards could then meet a name still in use, so they go through a
		// distant one first.
		const far = 1200
		for _, r := range all {
			if _, err := tx.Exec(ctx, table.move, userID, r.ID, r.From, r.From.Add(far)); err != nil {
				return err
			}
		}
		for _, r := range all {
			target := target(r.From)
			if _, err := tx.Exec(ctx, table.remove, userID, r.ID, target); err != nil { // the later one stays
				return err
			}
			if _, err := tx.Exec(ctx, table.move, userID, r.ID, r.From.Add(far), target); err != nil {
				return err
			}
		}
	}
	return nil
}

// learned is what a statement changed about the invoices of its card, to undo the import.
type learned struct {
	DueDay   int                      `json:"due_day"`  // after
	Before   *int                     `json:"before"`   // the due day until then
	Closings map[date.Month]date.Date `json:"closings"` // until then
}

// learnInvoice takes from a card statement when its invoice opened and closed, and the due day
// if it is not known yet or is wrong. It returns nil when the period is not the one of an invoice.
func learnInvoice(ctx context.Context, tx pgx.Tx, userID uuid.UUID, in ImportInput) (*date.Month, error) {
	cycle, ok := budget.Invoice(in.From, in.To)
	if !ok {
		return nil, nil
	}
	n, err := calendars(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(n.accounts, func(a Account) bool { return a.ID == in.AccountID && a.Kind == statement.CreditCard })
	if i < 0 {
		return nil, nil
	}
	calendar, had := n.calendars[in.AccountID]
	was := learned{DueDay: calendar.DueDay, Before: n.accounts[i].DueDay, Closings: calendar.Known}
	latest := true
	for known := range calendar.Known {
		latest = latest && !cycle.Before(known)
	}
	closings := func() error {
		if err := knownClosing(ctx, tx, userID, in.AccountID, cycle, in.To, true); err != nil {
			return err
		}
		return knownClosing(ctx, tx, userID, in.AccountID, cycle.Add(-1), in.From, true)
	}
	if !had || (latest && calendar.Disagrees(cycle, in.To)) {
		was.DueDay = in.To.AddDays(budget.DaysToDue).Day()
		err = setDueDay(ctx, tx, userID, in.AccountID, &was.DueDay, func() error {
			// What was expected of the next invoices followed the wrong day.
			if _, err := tx.Exec(ctx, `DELETE FROM closings WHERE user_id = $1 AND account_id = $2 AND cycle > $3`, userID, in.AccountID, cycle); err != nil {
				return err
			}
			return closings()
		})
	} else {
		err = closings()
	}
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE imports SET learned = $3 WHERE user_id = $1 AND id = $2`, userID, in.ID, was)
	return &cycle, err
}

// forget undoes learnInvoice, except for a due day that the user changed since then.
func forget(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID, was *learned) error {
	if was == nil {
		return nil
	}
	var now *int
	if err := tx.QueryRow(ctx, `SELECT due_day FROM accounts WHERE user_id = $1 AND id = $2`, userID, accountID).Scan(&now); err != nil {
		return err
	}
	if now == nil || *now != was.DueDay {
		return nil
	}
	if err := setDueDay(ctx, tx, userID, accountID, was.Before, nil); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM closings WHERE user_id = $1 AND account_id = $2`, userID, accountID); err != nil {
		return err
	}
	for cycle, closes := range was.Closings {
		if err := knownClosing(ctx, tx, userID, accountID, cycle, closes, true); err != nil {
			return err
		}
	}
	return nil
}

// placeInstallments puts each expected instalment of a card in its own invoice. Their dates are
// not enough: two of them, a month apart, can fall between the same two closings.
func placeInstallments(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID) error {
	n, err := calendars(ctx, tx, userID)
	if err != nil {
		return err
	}
	calendar, ok := n.calendars[accountID]
	if !ok {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, plan_id, installment, date, cycle, expected FROM transactions
		WHERE user_id = $1 AND account_id = $2 AND plan_id IS NOT NULL
		ORDER BY plan_id, cycle IS NULL, installment`, userID, accountID) // the ones placed by the bank first
	if err != nil {
		return err
	}
	type row struct {
		ID, Plan uuid.UUID
		Number   int
		Date     date.Date
		Cycle    *date.Month
		Expected bool
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	var base row
	for _, r := range all {
		if r.Plan != base.Plan {
			base = r
			base.Cycle = new(n.cycleOf(r.Cycle, accountID, r.Date))
		}
		if r.Expected && r.Cycle == nil {
			cycle := base.Cycle.Add(r.Number - base.Number)
			batch.Queue(`UPDATE transactions SET cycle = $3, date = $4 WHERE user_id = $1 AND id = $2`,
				userID, r.ID, cycle, calendar.Within(cycle, r.Date))
		}
	}
	return tx.SendBatch(ctx, batch).Close()
}
