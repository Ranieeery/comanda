package budget

import (
	"slices"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

// Entry is a transaction, as far as the budget cares.
type Entry struct {
	Cycle       date.Month
	Date        date.Date
	AmountCents int64
	SharedCents int64 // the part of other people, always positive
	Kind        string
	AccountID   uuid.UUID
	Description string
	Installment bool
	Expected    bool
	FixedID     *uuid.UUID
	FromGoal    bool // paid with what was saved before, so it takes nothing from the cycle
}

// own is the part of the user.
func (e Entry) own() int64 {
	if e.AmountCents < 0 {
		return e.AmountCents + e.SharedCents
	}
	return e.AmountCents - e.SharedCents
}

// settles tells what only moves money that already counted. On a card, it pays the invoice.
func (e Entry) settles() bool { return e.Kind == statement.Transfer || e.Kind == statement.Repayment }

// Plan is what the user wants for a cycle.
type Plan struct {
	IncomeCents int64 `json:"income_cents"`
	SaveCents   int64 `json:"save_cents"`
}

// Fixed is an expense that repeats every cycle. Until it happens, the amount given by the user
// counts. Then the real one takes its place.
type Fixed struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	AmountCents int64      `json:"amount_cents"` // 0 when it no longer exists in the cycle
	Estimated   bool       `json:"estimated"`
	Day         int        `json:"day"`
	AccountID   *uuid.UUID `json:"account_id"` // null when it ended and its account was deleted
	CategoryID  *uuid.UUID `json:"category_id"`
	PaidCents   *int64     `json:"paid_cents"` // null until it happens
	Date        date.Date  `json:"date"`       // when it should happen, or the last time it did
}

type Totals struct {
	Fixed        int64 `json:"fixed_cents"`
	Installments int64 `json:"installments_cents"`
	Occasional   int64 `json:"occasional_cents"`
	Tabs         int64 `json:"tabs_cents"`     // from the tabs that others have for the user, when they count
	Received     int64 `json:"received_cents"` // only for information: the income is what the user planned
}

// Sum classifies what happened in a cycle and fills in the fixed expenses.
func Sum(entries []Entry, cycle date.Month, calendar Calendar, fixed []Fixed) (Totals, []Fixed) {
	var t Totals
	fixed = append([]Fixed{}, fixed...)
	byID := map[uuid.UUID]*Fixed{}
	for i := range fixed {
		fixed[i].PaidCents = nil
		fixed[i].Date = dayIn(calendar, cycle, fixed[i].Day)
		byID[fixed[i].ID] = &fixed[i]
	}
	for _, e := range entries {
		if e.Cycle != cycle || e.settles() {
			continue
		}
		if e.Kind == statement.Income {
			t.Received += e.AmountCents
			continue
		}
		switch f := known(byID, e.FixedID); {
		case e.FromGoal:
		case e.Installment:
			t.Installments -= e.own()
		case f != nil:
			if f.PaidCents == nil {
				f.PaidCents, f.Date = new(int64(0)), e.Date
			}
			*f.PaidCents -= e.own()
			if f.Date.Before(e.Date) {
				f.Date = e.Date
			}
		default:
			t.Occasional -= e.own()
		}
	}
	fixed = slices.DeleteFunc(fixed, func(f Fixed) bool { return f.AmountCents == 0 && f.PaidCents == nil })
	for _, f := range fixed {
		t.Fixed += f.cost()
	}
	return t, fixed
}

func known(all map[uuid.UUID]*Fixed, id *uuid.UUID) *Fixed {
	if id == nil {
		return nil
	}
	return all[*id]
}

func (f Fixed) cost() int64 {
	if f.PaidCents != nil {
		return *f.PaidCents
	}
	return f.AmountCents
}

// dayIn finds when a day of the month falls in the cycle.
func dayIn(c Calendar, cycle date.Month, day int) date.Date {
	from := c.From(cycle)
	for _, month := range []date.Month{from.Month(), from.Month().Add(1)} {
		if d := month.Day(day); !d.Before(from) {
			return c.Within(cycle, d)
		}
	}
	return c.To(cycle)
}

// Left is the answer to "how much can I still spend".
func (p Plan) Left(t Totals) int64 {
	return p.IncomeCents - p.SaveCents - t.Fixed - t.Installments - t.Occasional - t.Tabs
}

// Card is a credit card on a day.
type Card struct {
	AccountID    uuid.UUID  `json:"account_id"`
	Name         string     `json:"name"`
	Cycle        date.Month `json:"cycle"` // of the open invoice. The due date may be in the next month.
	LimitCents   *int64     `json:"limit_cents"`
	FreeCents    *int64     `json:"free_cents"` // null when the limit is not known
	InvoiceCents int64      `json:"invoice_cents"`
	ClosedCents  int64      `json:"closed_cents"` // what is still to be paid of the closed invoice
	FutureCents  int64      `json:"future_cents"` // already in the next invoices
	Closes       date.Date  `json:"closes"`
	Due          date.Date  `json:"due"`
}

// Use computes the open invoice and the free limit. Everything on the card takes the limit,
// including future instalments. An invoice counts as paid when its due date has passed, since
// the payment may not have been recorded.
func (card *Card) Use(entries []Entry, calendar Calendar, opening map[date.Month]int64, today date.Date) {
	open := calendar.Of(today)
	card.FutureCents = 0
	for _, e := range entries {
		if e.AccountID == card.AccountID && open.Before(e.Cycle) && !e.settles() {
			card.FutureCents -= e.AmountCents
		}
	}
	invoice, before := settle(entries, card.AccountID, calendar, open, told(opening, open), today)
	if told(opening, open) == nil {
		before += BillOf(entries, card.AccountID, calendar, open.Add(-1), opening, today).Cents
	}
	card.InvoiceCents, card.ClosedCents = invoice.Cents, 0
	card.Cycle, card.Closes, card.Due = open, calendar.Closes(open), calendar.Due(open)
	if !calendar.Due(open.Add(-1)).Before(today) {
		card.ClosedCents = max(before, 0)
	}
	if card.LimitCents != nil {
		card.FreeCents = new(*card.LimitCents - card.ClosedCents - card.InvoiceCents - card.FutureCents)
	}
}

// Outflow is money that will leave a bank account.
type Outflow struct {
	Date        date.Date `json:"date"`
	Kind        string    `json:"kind"` // fixed, invoice or installment
	Name        string    `json:"name"`
	AmountCents int64     `json:"amount_cents"`
	Final       bool      `json:"final"` // the amount will not change
}

// Outflows lists what leaves the bank accounts until the end of the next cycle. What is paid
// with a card leaves with its invoice. fixed has the expenses of this cycle and of the next.
func Outflows(entries []Entry, cards []Card, calendars map[uuid.UUID]Calendar, main Calendar, fixed [2][]Fixed, today date.Date) []Outflow {
	out := []Outflow{}
	add := func(o Outflow) {
		if o.AmountCents > 0 {
			out = append(out, o)
		}
	}
	current := main.Of(today)
	onCard := map[uuid.UUID][2]int64{} // fixed expenses still to be charged
	isCard := map[uuid.UUID]bool{}
	for _, card := range cards {
		isCard[card.AccountID] = true
	}
	for i, list := range fixed {
		for _, f := range list {
			if f.PaidCents != nil {
				continue
			}
			if f.AccountID != nil && isCard[*f.AccountID] {
				coming := onCard[*f.AccountID]
				coming[i] += f.AmountCents
				onCard[*f.AccountID] = coming
				continue
			}
			add(Outflow{Date: f.Date, Kind: "fixed", Name: f.Name, AmountCents: f.AmountCents, Final: !f.Estimated})
		}
	}
	for _, card := range cards {
		calendar := calendars[card.AccountID]
		open := calendar.Of(today)
		add(Outflow{Date: calendar.Due(open.Add(-1)), Kind: "invoice", Name: card.Name, AmountCents: card.ClosedCents, Final: true})
		add(Outflow{Date: card.Due, Kind: "invoice", Name: card.Name, AmountCents: card.InvoiceCents + onCard[card.AccountID][0]})
		next := onCard[card.AccountID][1]
		for _, e := range entries {
			if e.AccountID == card.AccountID && e.Cycle == open.Add(1) && !e.settles() {
				next -= e.AmountCents
			}
		}
		add(Outflow{Date: calendar.Due(open.Add(1)), Kind: "invoice", Name: card.Name, AmountCents: next})
	}
	for _, e := range entries {
		if e.Expected && !isCard[e.AccountID] && !e.Cycle.Before(current) && !current.Add(1).Before(e.Cycle) {
			add(Outflow{Date: e.Date, Kind: "installment", Name: e.Description, AmountCents: -e.AmountCents, Final: true})
		}
	}
	slices.SortStableFunc(out, func(a, b Outflow) int { return b.Date.DaysUntil(a.Date) })
	return out
}
