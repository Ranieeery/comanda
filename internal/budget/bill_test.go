package budget

import (
	"testing"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

// The invoice of January opens on 24 November. The one before fell due on 1 December.
func TestBill(t *testing.T) {
	card := uuid.New()
	pays := func(day string, cents int64) Entry {
		e := entry("2027-01", day, cents, card)
		e.Kind = statement.Transfer
		return e
	}
	bought, refund := entry("2027-01", "2026-12-10", -100000, card), entry("2027-01", "2026-12-12", 3000, card)
	early := entry("2027-01", "2026-11-23", 14000, card) // listed in this invoice, but from before it opened
	for name, c := range map[string]struct {
		today         string
		opening       int64 // 0 when it is not known
		entries       []Entry
		cents, before int64
	}{
		"nothing paid":                    {"2026-12-20", 0, nil, 97000, 0},
		"paid in advance":                 {"2026-12-20", 0, []Entry{pays("2026-12-15", 20000)}, 77000, 0},
		"the payment of the one before":   {"2026-12-20", 0, []Entry{pays("2026-11-26", 450000)}, 97000, 0},
		"late, after a holiday":           {"2026-12-20", 0, []Entry{pays("2026-12-04", 450000)}, 97000, 0},
		"without the balance":             {"2026-12-20", 0, []Entry{early}, 83000, 0},
		"it took the refund and a cent":   {"2026-12-20", 450001, []Entry{early, pays("2026-11-26", 436000), pays("2026-12-15", 20000)}, 77001, 0},
		"overpaid":                        {"2026-12-20", 450000, []Entry{early, pays("2026-11-26", 450000)}, 83000, 0},
		"no record of the payment":        {"2026-12-20", 450000, nil, 97000, 0},
		"still to pay":                    {"2026-11-28", 450000, []Entry{early}, 97000, 436000},
		"partly paid, and still in time":  {"2026-11-28", 450000, []Entry{pays("2026-11-26", 400000)}, 97000, 50000},
		"partly paid, and the rest stays": {"2026-12-20", 450000, []Entry{pays("2026-11-26", 400000)}, 147000, 0},
	} {
		opening := map[date.Month]int64{}
		if c.opening != 0 {
			opening[month("2027-01")] = c.opening
		}
		all := append([]Entry{bought, refund, entry("2027-01", "2026-12-10", -5, uuid.New())}, c.entries...)
		got := Card{AccountID: card, LimitCents: new(int64(1000000))}
		got.Use(all, nubank, opening, day(c.today))
		if got.InvoiceCents != c.cents || got.ClosedCents != c.before || *got.FreeCents != 1000000-c.cents-c.before {
			t.Errorf("%s: invoice %d and %d before, want %d and %d", name, got.InvoiceCents, got.ClosedCents, c.cents, c.before)
		}
		bill := BillOf(all, card, nubank, month("2027-01"), opening, day(c.today))
		if bill.Cents != c.cents || bill.Cents+bill.PaidCents-bill.CarriedCents != 97000-early.AmountCents*int64(has(c.entries, early)) {
			t.Errorf("%s: %+v does not add up", name, bill)
		}
	}

	// After it closes, what was paid in advance is not asked again.
	got := Card{AccountID: card}
	if got.Use([]Entry{bought, pays("2026-12-15", 20000)}, nubank, nil, day("2026-12-28")); got.ClosedCents != 80000 || got.InvoiceCents != 0 {
		t.Errorf("closed: %+v", got)
	}
	// Without a due day there is no invoice, only what was spent in the month.
	if got.Use([]Entry{bought, pays("2026-12-15", 20000)}, Calendar{}, nil, day("2026-12-20")); got.InvoiceCents != 100000 {
		t.Errorf("without a due day: %+v", got)
	}
}

func has(all []Entry, one Entry) int {
	for _, e := range all {
		if e == one {
			return 1
		}
	}
	return 0
}
