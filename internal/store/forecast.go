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

var ErrNoDueDay = errors.New("the card has no due day yet")

// Forecast compares an invoice that did not open yet, as the bank has it, with the instalments
// expected in it.
type Forecast struct {
	Cycle      date.Month     `json:"cycle"`
	TotalCents int64          `json:"total_cents"` // of the instalments, for the bank
	Same       int            `json:"same"`
	Others     int            `json:"others"` // entries that are not instalments, which wait for the invoice to open
	Items      []ForecastItem `json:"items"`
}

// ForecastItem is a difference. Without a transaction the instalment is new, and without Cents the
// bank will not charge it.
type ForecastItem struct {
	TransactionID *uuid.UUID            `json:"transaction_id"`
	Description   string                `json:"description"`
	Installment   statement.Installment `json:"installment"`
	WasCents      *int64                `json:"was_cents"`
	Cents         *int64                `json:"cents"`
}

type expectation struct {
	ID          uuid.UUID
	Plan        uuid.UUID
	Number      int
	Count       int
	Date        date.Date
	Cycle       *date.Month
	Cents       int64
	Description string
	Store       string
	Expected    bool
}

// Forecast changes what is expected of the next invoices to what the bank says, or only tells what
// would change. None of it happened yet, so nothing is confirmed, and the entries of the file can
// still be imported when the invoice opens. It returns nil for any other statement.
//
// What is in keep stays as it is, although the bank does not have it.
func (s *Store) Forecast(ctx context.Context, userID, accountID uuid.UUID, file statement.Statement, keep []uuid.UUID, apply bool) (out *Forecast, err error) {
	cycle, isInvoice := budget.Invoice(file.From, file.To)
	if file.AccountKind != statement.CreditCard || !isInvoice {
		return nil, nil
	}
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var future bool
		if err := tx.QueryRow(ctx, `SELECT (now() AT TIME ZONE timezone)::date < $2 FROM users WHERE id = $1`, userID, file.From).Scan(&future); err != nil || !future {
			return err
		}
		if err := lockAccount(ctx, tx, userID, accountID); err != nil {
			return err
		}
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		if _, known := n.calendars[accountID]; !known {
			return ErrNoDueDay
		}
		rows, err := tx.Query(ctx, `
			SELECT t.id, t.plan_id, t.installment, p.count, t.date, t.cycle, t.amount_cents, t.description, t.store, t.expected
			FROM transactions t JOIN plans p ON p.user_id = $1 AND p.id = t.plan_id
			WHERE t.user_id = $1 AND t.account_id = $2 AND (t.cycle = $3 OR t.cycle IS NULL) ORDER BY t.date, t.id`, userID, accountID, cycle)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expectation])
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(e expectation) bool { return n.cycleOf(e.Cycle, accountID, e.Date) != cycle })

		out = &Forecast{Cycle: cycle, Items: []ForecastItem{}}
		var charged []statement.Item
		for _, item := range file.Items {
			if item.Installment == nil {
				out.Others++
				continue
			}
			charged = append(charged, item)
			out.TotalCents += item.AmountCents
		}
		found := pair(charged, all)
		for i, item := range charged {
			e, ok := found[i]
			switch {
			case !ok:
				out.Items = append(out.Items, ForecastItem{Description: item.Description, Installment: *item.Installment, Cents: &item.AmountCents})
				if apply {
					if err := expect(ctx, tx, userID, accountID, item); err != nil {
						return err
					}
				}
			case e.Cents == item.AmountCents || !e.Expected:
				out.Same++
			default:
				out.Items = append(out.Items, ForecastItem{&e.ID, e.Description, *item.Installment, &e.Cents, &item.AmountCents})
				if apply {
					if _, err := followAmount(ctx, tx, userID, e.Plan, e.Number, item.AmountCents); err != nil {
						return err
					}
				}
			}
		}
		for _, e := range all {
			if !e.Expected || paired(found, e.ID) {
				continue
			}
			out.Items = append(out.Items, ForecastItem{TransactionID: &e.ID, Description: e.Description, Installment: statement.Installment{Number: e.Number, Count: e.Count}, WasCents: &e.Cents})
			if !apply || slices.Contains(keep, e.ID) {
				continue
			}
			if _, err := tx.Exec(ctx, `DELETE FROM transactions WHERE user_id = $1 AND plan_id = $2 AND expected AND installment >= $3`, userID, e.Plan, e.Number); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				DELETE FROM plans p WHERE user_id = $1 AND id = $2
					AND NOT EXISTS (SELECT FROM transactions t WHERE t.user_id = $1 AND t.plan_id = p.id)`, userID, e.Plan); err != nil {
				return err
			}
		}
		if !apply {
			return nil
		}
		return placeInstallments(ctx, tx, userID, accountID)
	})
	return out, err
}

// pair finds the expected instalment of each entry, by its position. A first instalment may be much
// bigger than the others, so the name of the store and the number are enough when nothing is closer.
func pair(items []statement.Item, all []expectation) map[int]expectation {
	found, used := map[int]expectation{}, map[uuid.UUID]bool{}
	near := func(i statement.Item, e expectation) bool {
		return max(i.AmountCents-e.Cents, e.Cents-i.AmountCents) <= int64(e.Count)
	}
	for _, fits := range []func(statement.Item, expectation) bool{
		func(i statement.Item, e expectation) bool { return i.Store == e.Store && i.AmountCents == e.Cents },
		func(i statement.Item, e expectation) bool { return i.Store == e.Store && near(i, e) },
		near,
		func(i statement.Item, e expectation) bool { return i.Store == e.Store },
	} {
		for i, item := range items {
			if _, done := found[i]; done {
				continue
			}
			for _, e := range all {
				if !used[e.ID] && item.Installment.Number == e.Number && item.Installment.Count == e.Count && fits(item, e) {
					found[i], used[e.ID] = e, true
					break
				}
			}
		}
	}
	return found
}

func paired(found map[int]expectation, id uuid.UUID) bool {
	for _, e := range found {
		if e.ID == id {
			return true
		}
	}
	return false
}

// expect starts a purchase that only the bank knew, from the instalment in the file on.
func expect(ctx context.Context, tx pgx.Tx, userID, accountID uuid.UUID, item statement.Item) error {
	var plan uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO plans (user_id, account_id, description, store, count) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		userID, accountID, item.Description, item.Store, item.Installment.Count).Scan(&plan); err != nil {
		return err
	}
	return installments{
		account: accountID, description: item.Description, first: item.Installment.Number, last: item.Installment.Count,
		date: item.Date, cents: item.AmountCents, of: item.AmountCents,
	}.insert(ctx, tx, userID, plan)
}
