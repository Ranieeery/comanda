package budget

import (
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
)

// Bill is what a card asks in a cycle, with the arithmetic of the bank: the purchases minus the
// refunds, minus what was paid before it closed, and with what was left from the one before.
type Bill struct {
	AccountID    uuid.UUID `json:"account_id"`
	Cents        int64     `json:"cents"`
	PaidCents    int64     `json:"paid_cents"`    // of it, in advance
	CarriedCents int64     `json:"carried_cents"` // from the one before. Negative when it was overpaid.
}

// A payment made on the due date, such as a boleto, may take some days to reach the card.
const latePayment = 3 // days

// settle computes an invoice, and what is still owed of the one before when the bank told how much
// it was (opening). Without that, before is what was paid of it, as a negative.
//
// The payments that arrive until the due date, or soon after it, are of the invoice before, and the later ones pay this one.
func settle(entries []Entry, account uuid.UUID, calendar Calendar, cycle date.Month, opening *int64, today date.Date) (invoice Bill, before int64) {
	invoice.AccountID = account
	from, deadline := calendar.From(cycle), calendar.Due(cycle.Add(-1)).AddDays(latePayment)
	var paid, early int64
	for _, e := range entries {
		switch {
		case e.AccountID != account || e.Cycle != cycle:
		case !e.settles():
			invoice.Cents -= e.AmountCents
			if e.AmountCents > 0 && e.Date.Before(from) {
				early += e.AmountCents // the bank took it from the invoice before, which was already closed
			}
		case calendar.DueDay == 0 || e.AmountCents < 0: // without an invoice there is nothing to pay
		case deadline.Before(e.Date):
			invoice.PaidCents += e.AmountCents
		default:
			paid += e.AmountCents
		}
	}
	before = -paid
	if opening != nil {
		before += *opening - early
		invoice.CarriedCents = early
		// Until the deadline the rest may still be paid. After it, without any payment recorded, the
		// likeliest is that only the record is missing.
		if before < 0 || (paid > 0 && deadline.Before(today)) {
			invoice.CarriedCents += before
		}
	}
	invoice.Cents += invoice.CarriedCents - invoice.PaidCents
	return invoice, before
}

// BillOf is the one of a card in a cycle. opening has what the bank said that was owed when
// each one opened.
func BillOf(entries []Entry, account uuid.UUID, calendar Calendar, cycle date.Month, opening map[date.Month]int64, today date.Date) Bill {
	invoice, _ := settle(entries, account, calendar, cycle, told(opening, cycle), today)
	return invoice
}

func told(opening map[date.Month]int64, cycle date.Month) *int64 {
	if cents, ok := opening[cycle]; ok {
		return &cents
	}
	return nil
}
