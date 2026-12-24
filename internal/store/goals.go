package store

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

var (
	ErrUnknownGoal = errors.New("unknown goal")
	ErrNotEnough   = errors.New("there is not enough money there")
)

// Goals is what the user saved, and what it is for.
type Goals struct {
	Cycle     date.Month   `json:"cycle"` // the current one
	ByCard    bool         `json:"by_card"`
	FreeCents int64        `json:"free_cents"` // saved without a goal. Negative when more was spent than that.
	Closed    *ClosedCycle `json:"closed"`     // null when the income was not known in the cycle before
	Goals     []Goal       `json:"goals"`
}

// ClosedCycle is the result of the last cycle that ended.
type ClosedCycle struct {
	Cycle     date.Month `json:"cycle"`
	SaveCents int64      `json:"save_cents"`
	LeftCents int64      `json:"left_cents"`
	Seen      bool       `json:"seen"` // the user already decided what to do with it
}

type Goal struct {
	ID uuid.UUID `json:"id"`
	GoalInput
	SavedCents int64       `json:"saved_cents"` // what it has now
	UsedCents  int64       `json:"used_cents"`  // what it already paid
	Cycles     []GoalCycle `json:"cycles"`      // what was put in each one, oldest first
	Uses       []GoalUse   `json:"uses"`        // newest first
}

type GoalInput struct {
	Name        string      `json:"name"`
	Icon        string      `json:"icon"`
	TargetCents int64       `json:"target_cents"`
	Due         *date.Month `json:"due"`
	StartCents  int64       `json:"start_cents"` // what the user already had
}

type GoalCycle struct {
	Cycle       date.Month `json:"cycle"`
	AmountCents int64      `json:"amount_cents"`
}

// GoalUse is what a goal paid: a transaction, or a whole purchase in instalments.
type GoalUse struct {
	Date        date.Date `json:"date"`
	Description string    `json:"description"`
	AmountCents int64     `json:"amount_cents"` // negative for a refund
}

// GoalMove puts money in a goal, or takes it back when negative.
type GoalMove struct {
	GoalID      uuid.UUID `json:"goal_id"`
	AmountCents int64     `json:"amount_cents"`
}

func (s *Store) Goals(ctx context.Context, userID uuid.UUID, today date.Date) (out Goals, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		out, err = goals(ctx, tx, userID, today)
		return err
	})
	return out, err
}

// goals computes everything again from the cycles that ended, so correcting an old purchase also
// corrects what was saved.
func goals(ctx context.Context, tx pgx.Tx, userID uuid.UUID, today date.Date) (out Goals, err error) {
	out.Goals = []Goal{}
	n, current, err := loadPast(ctx, tx, userID, today)
	if err != nil {
		return out, err
	}
	out.Cycle, out.ByCard = current, n.main.DueDay != 0
	var seen *date.Month
	if err := tx.QueryRow(ctx, `SELECT goals_seen FROM users WHERE id = $1`, userID).Scan(&seen); err != nil {
		return out, err
	}
	for i, past := range n.past(current) {
		out.FreeCents += past.Saved
		if i == 0 {
			out.Closed = &ClosedCycle{past.ID, past.Plan.SaveCents, past.Left, seen != nil && !seen.Before(past.ID)}
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT id, name, icon, target_cents, due, start_cents, ended FROM goals WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return out, err
	}
	all := map[uuid.UUID]*Goal{}
	var order, ended []uuid.UUID
	var g Goal
	var isEnded bool
	if _, err = pgx.ForEachRow(rows, []any{&g.ID, &g.Name, &g.Icon, &g.TargetCents, &g.Due, &g.StartCents, &isEnded}, func() error {
		g.SavedCents, g.Cycles, g.Uses = g.StartCents, []GoalCycle{}, []GoalUse{}
		all[g.ID] = new(g)
		if order = append(order, g.ID); isEnded {
			ended = append(ended, g.ID)
		}
		return nil
	}); err != nil {
		return out, err
	}

	rows, err = tx.Query(ctx, `SELECT goal_id, date, amount_cents FROM goal_moves WHERE user_id = $1 ORDER BY date, created_at`, userID)
	if err != nil {
		return out, err
	}
	var id uuid.UUID
	var day date.Date
	var cents int64
	if _, err = pgx.ForEachRow(rows, []any{&id, &day, &cents}, func() error {
		g, cycle := all[id], n.main.Of(day)
		g.SavedCents += cents
		out.FreeCents -= cents
		if last := len(g.Cycles) - 1; last >= 0 && g.Cycles[last].Cycle == cycle {
			g.Cycles[last].AmountCents += cents
		} else {
			g.Cycles = append(g.Cycles, GoalCycle{cycle, cents})
		}
		return nil
	}); err != nil {
		return out, err
	}

	// Only the part of the user, as in the budget.
	rows, err = tx.Query(ctx, `
		SELECT coalesce(t.goal_id, p.goal_id), min(t.date), coalesce(p.description, min(t.description)),
			sum(-t.amount_cents - sign(-t.amount_cents) * coalesce((SELECT sum(amount_cents) FROM shares s WHERE s.user_id = $1 AND s.transaction_id = t.id), 0))::bigint
		FROM transactions t LEFT JOIN plans p ON p.user_id = $1 AND p.id = t.plan_id
		WHERE t.user_id = $1 AND t.kind IN ('expense', 'refund') AND coalesce(t.goal_id, p.goal_id) IS NOT NULL
		GROUP BY 1, coalesce(t.plan_id, t.id), p.description ORDER BY 2 DESC, 3`, userID)
	if err != nil {
		return out, err
	}
	var use GoalUse
	if _, err = pgx.ForEachRow(rows, []any{&id, &use.Date, &use.Description, &use.AmountCents}, func() error {
		g := all[id]
		g.Uses = append(g.Uses, use)
		g.UsedCents += use.AmountCents
		g.SavedCents -= use.AmountCents
		return nil
	}); err != nil {
		return out, err
	}
	for _, id := range order {
		if slices.Contains(ended, id) {
			out.FreeCents += all[id].SavedCents // it went back when the goal was deleted
			continue
		}
		out.Goals = append(out.Goals, *all[id])
	}
	return out, nil
}

// CreateGoal does nothing when the ID already exists, because the first answer may have been lost.
func (s *Store) CreateGoal(ctx context.Context, userID, id uuid.UUID, in GoalInput) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO goals (user_id, id, name, icon, target_cents, due, start_cents) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (user_id, id) DO NOTHING`, userID, id, in.Name, in.Icon, in.TargetCents, in.Due, in.StartCents)
		return err
	})
}

func (s *Store) UpdateGoal(ctx context.Context, userID, id uuid.UUID, in GoalInput) error {
	return s.delete(ctx, userID, `
		UPDATE goals SET name = $3, icon = $4, target_cents = $5, due = $6, start_cents = $7 WHERE user_id = $1 AND id = $2 AND NOT ended`,
		id, in.Name, in.Icon, in.TargetCents, in.Due, in.StartCents)
}

// DeleteGoal gives back what the goal has. It stays in the database as ended, because what it paid
// still must not count in the cycles.
func (s *Store) DeleteGoal(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `UPDATE goals SET ended = true WHERE user_id = $1 AND id = $2 AND NOT ended`, id)
}

// MoveGoals moves money between what has no goal and the goals, all of it or nothing. The same ID
// moves only once.
func (s *Store) MoveGoals(ctx context.Context, userID, id uuid.UUID, today date.Date, moves []GoalMove) error {
	return known(s.as(ctx, userID, func(tx pgx.Tx) error {
		// Two confirmations at the same time must not use the same money.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		var done bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM goal_moves WHERE user_id = $1 AND id = $2)`, userID, id).Scan(&done); err != nil || done {
			return err
		}
		now, err := goals(ctx, tx, userID, today)
		if err != nil {
			return err
		}
		var total int64
		for _, m := range moves {
			i := slices.IndexFunc(now.Goals, func(g Goal) bool { return g.ID == m.GoalID })
			if i < 0 {
				return ErrUnknownGoal
			}
			if m.AmountCents < 0 && now.Goals[i].SavedCents+m.AmountCents < 0 {
				return ErrNotEnough
			}
			total += m.AmountCents
			if _, err := tx.Exec(ctx, `
				INSERT INTO goal_moves (user_id, id, goal_id, date, amount_cents) VALUES ($1, $2, $3, $4, $5)`, userID, id, m.GoalID, today, m.AmountCents); err != nil {
				return err
			}
		}
		if total > 0 && total > now.FreeCents {
			return ErrNotEnough
		}
		return sawCycle(ctx, tx, userID, now.Cycle.Add(-1))
	}))
}

// LeaveWithoutGoal records that the user saw the result of a cycle, and left the money as it is.
func (s *Store) LeaveWithoutGoal(ctx context.Context, userID uuid.UUID, cycle date.Month) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error { return sawCycle(ctx, tx, userID, cycle) })
}

func sawCycle(ctx context.Context, tx pgx.Tx, userID uuid.UUID, cycle date.Month) error {
	_, err := tx.Exec(ctx, `UPDATE users SET goals_seen = greatest(goals_seen, $2) WHERE id = $1`, userID, cycle)
	return err
}

// payingGoal is the goal of a transaction. Only spending can use its money.
func payingGoal(kind string, goal *uuid.UUID) *uuid.UUID {
	if kind != statement.Expense && kind != statement.Refund {
		return nil
	}
	return goal
}
