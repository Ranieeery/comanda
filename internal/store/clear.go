package store

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/date"
)

// ClearRecords deletes everything that happened, and keeps what the user set up.
func (s *Store) ClearRecords(ctx context.Context, userID uuid.UUID) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		// An import that is running ends first, instead of leaving half of it here.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM accounts WHERE user_id = $1 ORDER BY id FOR UPDATE`, userID); err != nil {
			return err
		}
		n, err := calendars(ctx, tx, userID)
		if err != nil {
			return err
		}
		var today date.Date
		if err := tx.QueryRow(ctx, `SELECT (now() AT TIME ZONE timezone)::date FROM users WHERE id = $1`, userID).Scan(&today); err != nil {
			return err
		}
		for _, sql := range []string{
			keepAll,
			`DELETE FROM kept_debts WHERE user_id = $1`,
			// The IDs stay, as in forever: a phone may still be sending one of them.
			`WITH gone AS (DELETE FROM transactions WHERE user_id = $1 RETURNING id, plan_id)
				INSERT INTO deleted (user_id, id) SELECT $1, id FROM gone WHERE plan_id IS NULL ON CONFLICT DO NOTHING`,
			`WITH gone AS (DELETE FROM plans WHERE user_id = $1 RETURNING id)
				INSERT INTO deleted (user_id, id) SELECT $1, id FROM gone ON CONFLICT DO NOTHING`,
			`DELETE FROM imports WHERE user_id = $1`,
			// The goals go back to what the user already had before using the app.
			`DELETE FROM goal_moves WHERE user_id = $1`,
			`DELETE FROM goals WHERE user_id = $1 AND ended`,
			`UPDATE users SET goals_seen = NULL WHERE id = $1`,
		} {
			if _, err := tx.Exec(ctx, sql, userID); err != nil {
				return err
			}
		}
		// The past cycles are computed from what was planned for them, and without any spending
		// each one would say that everything was saved. So what counts now starts now.
		current := n.main.Of(today)
		for _, sql := range []string{
			`DELETE FROM budgets b WHERE user_id = $1 AND EXISTS (
				SELECT 1 FROM budgets l WHERE l.user_id = $1 AND l.from_cycle > b.from_cycle AND l.from_cycle <= $2)`,
			`UPDATE budgets SET from_cycle = $2 WHERE user_id = $1 AND from_cycle < $2`,
			`DELETE FROM fixed_amounts a WHERE user_id = $1 AND EXISTS (
				SELECT 1 FROM fixed_amounts l WHERE l.user_id = $1 AND l.fixed_id = a.fixed_id AND l.from_cycle > a.from_cycle AND l.from_cycle <= $2)`,
			`UPDATE fixed_amounts SET from_cycle = $2 WHERE user_id = $1 AND from_cycle < $2`,
			// The ones that ended only explained the past.
			`DELETE FROM fixed_expenses f WHERE user_id = $1 AND $2::date IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM fixed_amounts a WHERE a.user_id = $1 AND a.fixed_id = f.id AND a.amount_cents > 0)`,
		} {
			if _, err := tx.Exec(ctx, sql, userID, current); err != nil {
				return err
			}
		}
		return nil
	})
}
