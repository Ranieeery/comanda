package store

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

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
	Expected      bool       `json:"expected"`
	Cycle         date.Month `json:"cycle"`
}

type PlanInput struct {
	ID          uuid.UUID  `json:"id"`
	AccountID   uuid.UUID  `json:"account_id"`
	CategoryID  *uuid.UUID `json:"category_id"`
	Date        date.Date  `json:"date"` // of the current instalment
	TotalCents  int64      `json:"total_cents"`
	Description string     `json:"description"`
	Count       int        `json:"count"`
	Current     int        `json:"current"` // the first one to record, for a purchase already going on
}

// Plans returns the purchases with an instalment on this day or later, the first to end first.
func (s *Store) Plans(ctx context.Context, userID uuid.UUID, from date.Date) (plans []Plan, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			WITH going AS (
				SELECT plan_id, max(date) AS ends FROM transactions
				WHERE user_id = $1 AND plan_id IS NOT NULL GROUP BY plan_id HAVING max(date) >= $2
			)
			SELECT p.id, p.account_id, p.description, p.count, t.id, t.installment, t.date, t.amount_cents, t.expected, t.cycle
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
		_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.AccountID, &p.Description, &p.Count, &i.TransactionID, &i.Number, &i.Date, &i.AmountCents, &i.Expected, &cycle}, func() error {
			if len(plans) == 0 || plans[len(plans)-1].ID != p.ID {
				p.Installments = nil
				plans = append(plans, p)
			}
			i.Cycle = n.cycleOf(cycle, p.AccountID, i.Date)
			last := &plans[len(plans)-1]
			last.Installments = append(last.Installments, i)
			return nil
		})
		return err
	})
	return plans, err
}

// CreatePlan does nothing when the ID already exists, like CreateTransaction.
func (s *Store) CreatePlan(ctx context.Context, userID uuid.UUID, in PlanInput) (created bool, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO plans (user_id, id, account_id, description, store, count) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (user_id, id) DO NOTHING`,
			userID, in.ID, in.AccountID, in.Description, statement.Store(in.Description), in.Count)
		if err != nil {
			return err
		}
		if created = tag.RowsAffected() == 1; !created {
			return nil
		}
		each := in.TotalCents / int64(in.Count)
		rest := installments{
			account: in.AccountID, category: in.CategoryID, description: in.Description,
			first: in.Current, last: in.Count, date: in.Date, cents: each, confirmed: 1,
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
	date         date.Date // of the first of them
	cents, extra int64     // the first also has the extra
	confirmed    int       // how many of them already happened
}

func (n installments) insert(ctx context.Context, tx pgx.Tx, userID, plan uuid.UUID) error {
	if n.first > n.last {
		return nil
	}
	batch := &pgx.Batch{}
	for i := n.first; i <= n.last; i++ {
		cents := n.cents
		if i == n.first {
			cents += n.extra
		}
		batch.Queue(`
			INSERT INTO transactions (id, user_id, account_id, category_id, date, amount_cents, kind, description, store, plan_id, installment, expected)
			VALUES (uuidv7(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			userID, n.account, n.category, n.date.AddMonths(i-n.first), cents, statement.Expense, n.description,
			statement.Store(n.description), plan, i, i-n.first >= n.confirmed)
	}
	return tx.SendBatch(ctx, batch).Close()
}

// EndPlan removes the instalments still expected after a day, because the purchase was paid in
// advance or refunded.
func (s *Store) EndPlan(ctx context.Context, userID, id uuid.UUID, after date.Date) error {
	return s.delete(ctx, userID, `
		DELETE FROM transactions WHERE user_id = $1 AND plan_id = $2 AND expected AND date > $3`, id, after)
}

// DeletePlan removes the purchase and all of its instalments.
func (s *Store) DeletePlan(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `DELETE FROM plans WHERE user_id = $1 AND id = $2`, id)
}
