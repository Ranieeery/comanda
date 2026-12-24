// Package budget computes the cycle and how much can still be spent. It knows nothing of the
// database, and docs/PRODUCT.md explains its rules.
package budget

import "github.com/Ranieeery/comanda/internal/date"

// DaysToDue is how long after the closing Nubank's invoice falls due.
const DaysToDue = 7

// Calendar says when each cycle starts and ends. A cycle is named after the month in which its
// invoice falls due, and goes from one closing to the day before the next: a purchase on the
// closing day already belongs to the next invoice.
//
// Without a card, the cycles are the months of the calendar.
type Calendar struct {
	DueDay int                      // 0 without a card
	Known  map[date.Month]date.Date // closings read from a statement or given by the user
}

func (c Calendar) Closes(cycle date.Month) date.Date {
	if day, ok := c.Known[cycle]; ok {
		return day
	}
	if c.DueDay == 0 {
		return cycle.First()
	}
	return cycle.Day(c.DueDay).AddDays(-DaysToDue)
}

func (c Calendar) From(cycle date.Month) date.Date { return c.Closes(cycle.Add(-1)) }
func (c Calendar) To(cycle date.Month) date.Date   { return c.Closes(cycle).AddDays(-1) }

// Due is the next business day when the day of the card falls on a weekend or a holiday. The closing
// does not move with it: the bank counts it from the day of the card.
func (c Calendar) Due(cycle date.Month) date.Date {
	if c.DueDay == 0 {
		return cycle.First()
	}
	return cycle.Day(c.DueDay).NextBusinessDay()
}

// Of is the cycle that has the day.
func (c Calendar) Of(day date.Date) date.Month {
	cycle := day.Month().Add(-1)
	for !day.Before(c.Closes(cycle)) {
		cycle = cycle.Add(1)
	}
	return cycle
}

// Within moves a day to the cycle, when it is out of it.
func (c Calendar) Within(cycle date.Month, day date.Date) date.Date {
	if from := c.From(cycle); day.Before(from) {
		return from
	}
	if to := c.To(cycle); to.Before(day) {
		return to
	}
	return day
}

// Shift is how many months the names of the cycles move when the calendar changes, since the
// same invoice may now fall due in another month. The cycle that has the day is the reference.
func Shift(from, to Calendar, day date.Date) int {
	to.Known = nil
	cycle := from.Of(day)
	closes := from.Closes(cycle)
	best := 0
	for _, n := range []int{-1, 1} {
		if apart(to.Closes(cycle.Add(n)), closes) < apart(to.Closes(cycle.Add(best)), closes) {
			best = n
		}
	}
	return best
}

func apart(a, b date.Date) int { return max(a.DaysUntil(b), b.DaysUntil(a)) }

// Disagrees tells if a closing read from a statement does not fit the due day. A weekend or a
// holiday may move it a little.
func (c Calendar) Disagrees(cycle date.Month, closes date.Date) bool {
	c.Known = nil
	return apart(c.Closes(cycle), closes) > 3
}

// ClosedBy is the cycle that a closing ends.
func ClosedBy(closes date.Date) date.Month { return closes.AddDays(DaysToDue).Month() }

// Invoice recognizes the period of a card statement, which goes from one closing to the next.
func Invoice(from, to date.Date) (cycle date.Month, ok bool) {
	cycle = ClosedBy(to)
	return cycle, from.DaysUntil(to) >= 20 && ClosedBy(from) == cycle.Add(-1)
}
