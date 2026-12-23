package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

type FixedInput struct {
	Name        string     `json:"name"`
	AmountCents int64      `json:"amount_cents"`
	Estimated   bool       `json:"estimated"`
	Day         int        `json:"day"`
	AccountID   uuid.UUID  `json:"account_id"`
	CategoryID  *uuid.UUID `json:"category_id"`
	From        date.Month `json:"from"` // the cycle from which the amount counts
}

// CreateFixed records a fixed expense. The ID comes from the device, so sending twice creates one.
func (s *Store) CreateFixed(ctx context.Context, userID, id uuid.UUID, in FixedInput) error {
	return known(s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO fixed_expenses (user_id, id, account_id, category_id, name, estimated, day) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (user_id, id) DO NOTHING`, userID, id, in.AccountID, in.CategoryID, in.Name, in.Estimated, in.Day)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return setAmount(ctx, tx, userID, id, in.From, in.AmountCents)
	}))
}

// UpdateFixed changes the amount from a cycle on. The rest describes the expense in every cycle.
func (s *Store) UpdateFixed(ctx context.Context, userID, id uuid.UUID, in FixedInput) error {
	return known(s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE fixed_expenses SET account_id = $3, category_id = $4, name = $5, estimated = $6, day = $7 WHERE user_id = $1 AND id = $2`,
			userID, id, in.AccountID, in.CategoryID, in.Name, in.Estimated, in.Day)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return setAmount(ctx, tx, userID, id, in.From, in.AmountCents)
	}))
}

// setAmount also forgets the amounts of later cycles, which this one replaces.
func setAmount(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID, from date.Month, cents int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM fixed_amounts WHERE user_id = $1 AND fixed_id = $2 AND from_cycle >= $3`, userID, id, from); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO fixed_amounts (user_id, fixed_id, from_cycle, amount_cents) VALUES ($1, $2, $3, $4)`, userID, id, from, cents)
	return err
}

// EndFixed ends the expense from a cycle on, and removes it when it never counted before.
func (s *Store) EndFixed(ctx context.Context, userID, id uuid.UUID, from date.Month) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		var counted bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT FROM fixed_amounts a WHERE a.user_id = $1 AND a.fixed_id = f.id AND a.from_cycle < $3)
				OR EXISTS (SELECT FROM transactions t WHERE t.user_id = $1 AND t.fixed_id = f.id)
			FROM fixed_expenses f WHERE f.user_id = $1 AND f.id = $2`, userID, id, from).Scan(&counted)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if counted {
			return setAmount(ctx, tx, userID, id, from, 0)
		}
		_, err = tx.Exec(ctx, `DELETE FROM fixed_expenses WHERE user_id = $1 AND id = $2`, userID, id)
		return err
	})
}

// guesser proposes which fixed expense a transaction pays. Each one is proposed once per cycle.
type guesser struct {
	*snapshot
	byStore map[string]uuid.UUID // the last choice of the user
	unpaid  map[date.Month][]budget.Fixed
}

func newGuesser(ctx context.Context, tx pgx.Tx, userID uuid.UUID, from date.Date, stores []string) (*guesser, error) {
	n, err := load(ctx, tx, userID, func(n *snapshot) date.Month { return n.main.Of(from).Add(-1) })
	if err != nil {
		return nil, err
	}
	g := &guesser{snapshot: n, byStore: map[string]uuid.UUID{}, unpaid: map[date.Month][]budget.Fixed{}}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (store) store, fixed_id FROM transactions
		WHERE user_id = $1 AND store = ANY($2) AND store <> '' AND fixed_id IS NOT NULL
		ORDER BY store, updated_at DESC, id`, userID, stores)
	if err != nil {
		return nil, err
	}
	var name string
	var id uuid.UUID
	_, err = pgx.ForEachRow(rows, []any{&name, &id}, func() error {
		g.byStore[name] = id
		return nil
	})
	return g, err
}

func (g *guesser) guess(store string, cycle date.Month) *uuid.UUID {
	unpaid, seen := g.unpaid[cycle]
	if !seen {
		_, unpaid = g.sum(cycle)
		unpaid = slices.DeleteFunc(unpaid, func(f budget.Fixed) bool { return f.PaidCents != nil })
	}
	last, chosen := g.byStore[store]
	i := slices.IndexFunc(unpaid, func(f budget.Fixed) bool {
		if chosen {
			return f.ID == last
		}
		name := statement.Store(f.Name)
		return len(name) >= 4 && strings.Contains(store, name)
	})
	var id *uuid.UUID
	if i >= 0 {
		id = &unpaid[i].ID
		unpaid = slices.Concat(unpaid[:i], unpaid[i+1:])
	}
	g.unpaid[cycle] = unpaid
	return id
}

// Suggestion is what the user last chose for a store.
type Suggestion struct {
	CategoryID *uuid.UUID `json:"category_id"`
	FixedID    *uuid.UUID `json:"fixed_id"`
	PersonID   *uuid.UUID `json:"person_id"`
}

func (s *Store) Suggest(ctx context.Context, userID uuid.UUID, description string, day date.Date) (out Suggestion, err error) {
	store := statement.Store(description)
	found, err := s.lastCategories(ctx, userID, []string{store})
	if err != nil {
		return out, err
	}
	if len(found) > 0 {
		out.CategoryID = &found[0].CategoryID
	}
	return out, s.as(ctx, userID, func(tx pgx.Tx) error {
		g, err := newGuesser(ctx, tx, userID, day, []string{store})
		if err != nil {
			return err
		}
		out.FixedID = g.guess(store, g.main.Of(day))
		if f := byID(g.fixed, out.FixedID); f != nil && out.CategoryID == nil {
			out.CategoryID = f.CategoryID
		}
		people, err := findLastPeople(ctx, tx, userID, []string{store})
		if id, ok := people.shared[store]; ok {
			out.PersonID = &id
		}
		return err
	})
}

func byID(all []budget.Fixed, id *uuid.UUID) *budget.Fixed {
	for i := range all {
		if id != nil && all[i].ID == *id {
			return &all[i]
		}
	}
	return nil
}
