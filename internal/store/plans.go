package store

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

// Plan is a purchase in instalments.
type Plan struct {
	ID           uuid.UUID         `json:"id"`
	AccountID    uuid.UUID         `json:"account_id"`
	Description  string            `json:"description"`
	Count        int               `json:"count"`
	Installments []PlanInstallment `json:"installments"`
}

type PlanInstallment struct {
	TransactionID uuid.UUID  `json:"transaction_id"`
	Number        int        `json:"number"`
	Date          date.Date  `json:"date"`
	AmountCents   int64      `json:"amount_cents"`
	SharedCents   int64      `json:"shared_cents"` // the part of other people
	Expected      bool       `json:"expected"`
	Missing       bool       `json:"missing"` // the invoice was imported, and did not have it
	Cycle         date.Month `json:"cycle"`
}

type PlanInput struct {
	ID          uuid.UUID      `json:"id"`
	AccountID   uuid.UUID      `json:"account_id"`
	CategoryID  *uuid.UUID     `json:"category_id"`
	GoalID      *uuid.UUID     `json:"goal_id"` // whose money pays it, instead of the cycles
	Date        date.Date      `json:"date"`    // of the current instalment
	TotalCents  int64          `json:"total_cents"`
	Description string         `json:"description"`
	Count       int            `json:"count"`
	Current     int            `json:"current"` // the first one to record, for a purchase already going on
	Shares      []budget.Share `json:"shares"`  // of the whole purchase
}

// Plans returns the purchases with an instalment on this day or later, the first to end first.
func (s *Store) Plans(ctx context.Context, userID uuid.UUID, from date.Date) (plans []Plan, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		imported, err := importedInvoices(ctx, tx, userID, &n)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			WITH going AS (
				SELECT plan_id, max(date) AS ends FROM transactions
				WHERE user_id = $1 AND plan_id IS NOT NULL GROUP BY plan_id HAVING max(date) >= $2
			)
			SELECT p.id, p.account_id, p.description, p.count, t.id, t.installment, t.date, t.amount_cents, t.expected, t.cycle,
				coalesce((SELECT sum(amount_cents) FROM shares s WHERE s.user_id = $1 AND s.transaction_id = t.id), 0)::bigint
			FROM going
			JOIN plans p ON p.user_id = $1 AND p.id = going.plan_id
			JOIN transactions t ON t.user_id = $1 AND t.plan_id = p.id
			ORDER BY going.ends, p.id, t.installment`, userID, from)
		if err != nil {
			return err
		}
		plans = []Plan{}
		var p Plan
		var i PlanInstallment
		var cycle *date.Month
		_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.AccountID, &p.Description, &p.Count, &i.TransactionID, &i.Number, &i.Date, &i.AmountCents, &i.Expected, &cycle, &i.SharedCents}, func() error {
			if len(plans) == 0 || plans[len(plans)-1].ID != p.ID {
				p.Installments = nil
				plans = append(plans, p)
			}
			i.Cycle = n.cycleOf(cycle, p.AccountID, i.Date)
			i.Missing = i.Expected && imported[invoiceOf{p.AccountID, i.Cycle}]
			last := &plans[len(plans)-1]
			last.Installments = append(last.Installments, i)
			return nil
		})
		return err
	})
	return plans, err
}

type invoiceOf struct {
	card  uuid.UUID
	cycle date.Month
}

// importedInvoices tells which ones the user gave to the app. The bank charges the instalments of a
// month when its invoice opens, so any file of it, even an early one, has them all.
func importedInvoices(ctx context.Context, tx pgx.Tx, userID uuid.UUID, n *snapshot) (map[invoiceOf]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT i.account_id, i.date_from, i.date_to FROM imports i JOIN accounts a ON a.user_id = $1 AND a.id = i.account_id
		WHERE i.user_id = $1 AND a.kind = 'credit_card'`, userID)
	if err != nil {
		return nil, err
	}
	found := map[invoiceOf]bool{}
	var card uuid.UUID
	var from, to date.Date
	_, err = pgx.ForEachRow(rows, []any{&card, &from, &to}, func() error {
		if _, isInvoice := budget.Invoice(from, to); isInvoice {
			found[invoiceOf{card, n.calendarOf(card).Of(to.AddDays(-1))}] = true
		}
		return nil
	})
	return found, err
}

// CreatePlan does nothing when the ID already exists, like CreateTransaction.
func (s *Store) CreatePlan(ctx context.Context, userID uuid.UUID, in PlanInput) (created bool, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		if err := notDeleted(ctx, tx, userID, in.ID, false); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO plans (user_id, id, account_id, description, store, count, goal_id) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (user_id, id) DO NOTHING`,
			userID, in.ID, in.AccountID, in.Description, statement.Store(in.Description), in.Count, in.GoalID)
		if err != nil {
			return err
		}
		if created = tag.RowsAffected() == 1; !created {
			return nil
		}
		if err := notDeleted(ctx, tx, userID, in.ID, false); err != nil { // while this one waited for it
			return err
		}
		each := in.TotalCents / int64(in.Count)
		rest := installments{
			account: in.AccountID, category: in.CategoryID, description: in.Description,
			first: in.Current, last: in.Count, date: in.Date, cents: each, confirmed: 1,
			shares: in.Shares, of: in.TotalCents,
		}
		if in.Current == 1 {
			rest.extra = in.TotalCents - each*int64(in.Count) // the leftover cents go to the first
		}
		if err := rest.insert(ctx, tx, userID, in.ID); err != nil {
			return err
		}
		return placeInstallments(ctx, tx, userID, in.AccountID)
	})
	return created, known(err)
}

// installments are consecutive ones of a plan, one per month.
type installments struct {
	account      uuid.UUID
	category     *uuid.UUID
	description  string
	first, last  int
	date         date.Date      // of the first of them
	cents, extra int64          // the first also has the extra
	confirmed    int            // how many of them already happened
	shares       []budget.Share // of the amount below, in the same proportions
	of           int64
}

func (n installments) insert(ctx context.Context, tx pgx.Tx, userID, plan uuid.UUID) error {
	if n.first > n.last {
		return nil
	}
	batch := &pgx.Batch{}
	shares := map[uuid.UUID][]budget.Share{}
	for i := n.first; i <= n.last; i++ {
		cents := n.cents
		if i == n.first {
			cents += n.extra
		}
		id := uuid.NewV7()
		shares[id] = budget.Split(n.shares, n.of, cents)
		batch.Queue(`
			INSERT INTO transactions (id, user_id, account_id, category_id, date, amount_cents, kind, description, store, plan_id, installment, expected)
			VALUES ($12, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			userID, n.account, n.category, n.date.AddMonths(i-n.first), cents, statement.Expense, n.description,
			statement.Store(n.description), plan, i, i-n.first >= n.confirmed, id)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return addShares(ctx, tx, userID, shares)
}

// EndPlan removes the instalments still expected after a day, because the purchase was paid in
// advance or refunded.
func (s *Store) EndPlan(ctx context.Context, userID, id uuid.UUID, after date.Date) error {
	return s.delete(ctx, userID, `
		DELETE FROM transactions WHERE user_id = $1 AND plan_id = $2 AND expected AND date > $3`, id, after)
}

// DeletePlan removes the purchase and all of its instalments.
func (s *Store) DeletePlan(ctx context.Context, userID, id uuid.UUID) error {
	return s.forever(ctx, userID, id, `DELETE FROM plans WHERE user_id = $1 AND id = $2`)
}
