package statement

import (
	"strings"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
)

// Recorded is a transaction of the same account that no import has confirmed yet.
type Recorded struct {
	ID          uuid.UUID
	Date        date.Date
	AmountCents int64
	Description string
	Store       string
	Kind        string
	CategoryID  *uuid.UUID
	FixedID     *uuid.UUID
	PersonID    *uuid.UUID // who paid, in a repayment
	Installment *Installment
	Expected    bool // an instalment created in advance
}

// Match pairs an item with something recorded before. When it is not Sure, the user decides.
type Match struct {
	Recorded Recorded
	Sure     bool
}

// Reconcile looks for each item among what is recorded. Something recorded pairs with one item
// at most, and the surest pairs are made first.
func Reconcile(items []Item, recorded []Recorded) map[string]Match {
	matches, used := map[string]Match{}, map[uuid.UUID]bool{}
	for _, rule := range []struct {
		sure bool
		fits func(Item, Recorded) bool
	}{
		{true, func(i Item, r Recorded) bool { return sameInstallment(i, r) && i.Store == r.Store }},
		{true, func(i Item, r Recorded) bool {
			return i.Installment == nil && simple(r) && r.AmountCents == i.AmountCents && days(i, r) <= 3
		}},
		{false, sameInstallment}, // written with another name
		{false, func(i Item, r Recorded) bool { // the first one may be much bigger than the others
			return i.Installment != nil && r.Installment != nil && *i.Installment == *r.Installment && i.Store == r.Store && days(i, r) <= maxDrift
		}},
		{false, func(i Item, r Recorded) bool {
			return simple(r) && days(i, r) <= 5 && alike(i.Store, r.Store) && within(i.AmountCents, r.AmountCents, 20)
		}},
		{false, func(i Item, r Recorded) bool { return simple(r) && r.AmountCents == i.AmountCents && days(i, r) <= 7 }},
		{false, func(i Item, r Recorded) bool { // the whole purchase was written down at once
			return simple(r) && i.Installment != nil && i.Installment.Number == 1 && days(i, r) <= 5 &&
				near(i.AmountCents*int64(i.Installment.Count), r.AmountCents, i.Installment.Count)
		}},
	} {
		for _, item := range items {
			if _, done := matches[item.Key]; done {
				continue
			}
			best, found := Recorded{}, false
			for _, r := range recorded {
				if used[r.ID] || (r.AmountCents < 0) != (item.AmountCents < 0) || !rule.fits(item, r) {
					continue
				}
				if !found || better(item, r, best) {
					best, found = r, true
				}
			}
			if found {
				used[best.ID] = true
				matches[item.Key] = Match{Recorded: best, Sure: rule.sure}
			}
		}
	}
	return matches
}

func simple(r Recorded) bool { return r.Installment == nil }

// The bank moves old instalments to the opening of the cycle, so the day hardly counts. The
// limit only keeps apart equal purchases made at different times.
const maxDrift = 45 // days

func sameInstallment(i Item, r Recorded) bool {
	return i.Installment != nil && r.Installment != nil && *i.Installment == *r.Installment && days(i, r) <= maxDrift &&
		near(i.AmountCents, r.AmountCents, i.Installment.Count)
}

func better(i Item, a, b Recorded) bool {
	if same := a.Store == i.Store; same != (b.Store == i.Store) {
		return same
	}
	return days(i, a) < days(i, b)
}

func days(i Item, r Recorded) int {
	if d := i.Date.DaysUntil(r.Date); d >= 0 {
		return d
	}
	return r.Date.DaysUntil(i.Date)
}

// near allows a cent per instalment, since banks round in different ways.
func near(a, b int64, cents int) bool { return max(a-b, b-a) <= int64(cents) }

func within(a, b, percent int64) bool { return max(a-b, b-a)*100 <= max(a, -a)*percent }

func alike(a, b string) bool {
	return min(len(a), len(b)) >= 3 && (strings.Contains(a, b) || strings.Contains(b, a))
}
