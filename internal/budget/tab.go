package budget

import (
	"maps"
	"math/bits"
	"slices"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
)

// Share is the part of a transaction that belongs to someone else.
type Share struct {
	PersonID    uuid.UUID `json:"person_id"`
	AmountCents int64     `json:"amount_cents"` // always positive
}

// Split gives the same proportions to another amount. What rounding leaves over goes to the
// user, unless the whole amount belongs to others.
func Split(shares []Share, of, to int64) []Share {
	of, to = max(of, -of), max(to, -to)
	if of == to || of == 0 {
		return shares
	}
	out := []Share{}
	var sum, given int64
	for _, s := range shares {
		sum += s.AmountCents
		until := proportion(to, sum, of)
		if until > given {
			out = append(out, Share{PersonID: s.PersonID, AmountCents: until - given})
		}
		given = until
	}
	return out
}

// SameShares ignores the order.
func SameShares(a, b []Share) bool {
	parts := func(all []Share) map[uuid.UUID]int64 {
		m := map[uuid.UUID]int64{}
		for _, s := range all {
			m[s.PersonID] = s.AmountCents
		}
		return m
	}
	return maps.Equal(parts(a), parts(b))
}

// proportion is a*b/c, with b <= c, where a*b may not fit in 64 bits.
func proportion(a, b, c int64) int64 {
	high, low := bits.Mul64(uint64(a), uint64(b))
	result, _ := bits.Div64(high, low, uint64(c))
	return int64(result)
}

// Debt is a line of the tab of a person.
type Debt struct {
	PersonID    uuid.UUID
	Cycle       date.Month
	Due         date.Date // of the invoice
	AmountCents int64     // negative for what was given back
	Payment     bool
}

// Balance is what someone owes.
type Balance struct {
	OwedCents int64       `json:"owed_cents"` // until this cycle, negative when paid in advance
	LateCents int64       `json:"late_cents"`
	LateSince *date.Date  `json:"late_since"`
	Due       *date.Date  `json:"due"` // of the first debt to pay that is not late
	Next      []CycleDebt `json:"next"`
}

// Owes tells if there is something to pay, now or later, that was not paid in advance.
func (b Balance) Owes() bool {
	total := b.OwedCents
	for _, n := range b.Next {
		total += n.AmountCents
	}
	return total > 0
}

type CycleDebt struct {
	Cycle       date.Month `json:"cycle"`
	AmountCents int64      `json:"amount_cents"`
}

// Owe adds up a tab. What was paid settles the oldest debts first. A debt is late when the
// invoice that has it fell due, because by then the user paid for it.
func Owe(debts []Debt, current date.Month, today date.Date) Balance {
	b := Balance{Next: []CycleDebt{}}
	var paid int64
	next := map[date.Month]int64{}
	var owed []Debt
	for _, d := range debts {
		switch {
		case d.Payment:
			paid -= d.AmountCents
		case current.Before(d.Cycle):
			next[d.Cycle] += d.AmountCents
		case d.AmountCents < 0:
			paid -= d.AmountCents
		default:
			owed = append(owed, d)
		}
	}
	slices.SortStableFunc(owed, func(a, b Debt) int { return b.Due.DaysUntil(a.Due) })
	b.OwedCents = -paid
	for _, d := range owed {
		b.OwedCents += d.AmountCents
		switch {
		case b.OwedCents <= 0:
		case d.Due.Before(today):
			if b.LateCents = b.OwedCents; b.LateSince == nil {
				b.LateSince = &d.Due
			}
		case b.Due == nil:
			b.Due = &d.Due
		}
	}
	for cycle, cents := range next {
		if cents != 0 {
			b.Next = append(b.Next, CycleDebt{cycle, cents})
		}
	}
	slices.SortFunc(b.Next, func(a, b CycleDebt) int { return b.Cycle.First().DaysUntil(a.Cycle.First()) })
	return b
}
