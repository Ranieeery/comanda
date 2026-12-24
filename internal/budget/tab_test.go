package budget

import (
	"slices"
	"testing"
	"uuid"
)

func TestSplitKeepsTheProportions(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	for _, c := range []struct {
		shares []int64
		of, to int64
		want   []int64
	}{
		{[]int64{5000}, -10000, -3334, []int64{1667}},
		{[]int64{10000}, -10000, -3334, []int64{3334}},            // all of it
		{[]int64{5000, 5000}, -10000, -3333, []int64{1666, 1667}}, // still all of it
		{[]int64{1, 9999}, 10000, 100, []int64{100}},              // too little for one of them
		{[]int64{70, 30}, 100, 100, []int64{70, 30}},              // the same amount
		{[]int64{1e11 - 1}, 1e11, 1e11 - 1, []int64{99999999998}}, // does not fit in 64 bits halfway
	} {
		var shares []Share
		for i, cents := range c.shares {
			shares = append(shares, Share{[]uuid.UUID{a, b}[i], cents})
		}
		var got []int64
		for _, s := range Split(shares, c.of, c.to) {
			got = append(got, s.AmountCents)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%v of %d in %d: %v, want %v", c.shares, c.of, c.to, got, c.want)
		}
	}
}

func TestWhatSomeoneOwes(t *testing.T) {
	november := Debt{Cycle: month("2026-12"), Due: day("2026-12-01"), AmountCents: 3000}
	december := Debt{Cycle: month("2027-01"), Due: day("2027-01-01"), AmountCents: 5000}
	january := Debt{Cycle: month("2027-02"), Due: day("2027-02-01"), AmountCents: 700}
	pay := func(cents int64) Debt { return Debt{Cycle: month("2027-01"), AmountCents: -cents, Payment: true} }
	for name, c := range map[string]struct {
		debts            []Debt
		today            string
		owed, late, next int64
		since            string
		due              string
	}{
		"nothing":               {nil, "2026-12-23", 0, 0, 0, "", ""},
		"not due yet":           {[]Debt{december, january}, "2026-12-23", 5000, 0, 700, "", "2027-01-01"},
		"on the due date":       {[]Debt{december}, "2027-01-01", 5000, 0, 0, "", "2027-01-01"},
		"late":                  {[]Debt{january, december, november}, "2026-12-23", 8000, 3000, 700, "2026-12-01", "2027-01-01"},
		"paid a part":           {[]Debt{december, november, pay(1000)}, "2026-12-23", 7000, 2000, 0, "2026-12-01", "2027-01-01"},
		"paid the oldest":       {[]Debt{december, november, pay(3000)}, "2026-12-23", 5000, 0, 0, "", "2027-01-01"},
		"everything late":       {[]Debt{december, november, pay(3500)}, "2027-01-02", 4500, 4500, 0, "2027-01-01", ""},
		"paid in advance":       {[]Debt{december, january, pay(6000)}, "2026-12-23", -1000, 0, 700, "", ""},
		"a refund gives back":   {[]Debt{november, {Cycle: month("2027-01"), Due: day("2027-01-01"), AmountCents: -3000}}, "2026-12-23", 0, 0, 0, "", ""},
		"a refund of next time": {[]Debt{november, {Cycle: month("2027-02"), Due: day("2027-02-01"), AmountCents: -100}}, "2026-12-01", 3000, 0, -100, "", "2026-12-01"},
	} {
		got := Owe(c.debts, month("2027-01"), day(c.today))
		var next int64
		for _, n := range got.Next {
			next += n.AmountCents
		}
		since := ""
		if got.LateSince != nil {
			since = got.LateSince.String()
		}
		due := ""
		if got.Due != nil {
			due = got.Due.String()
		}
		if due != c.due {
			t.Errorf("%s: due on %q, want %q", name, due, c.due)
		}
		if got.OwedCents != c.owed || got.LateCents != c.late || next != c.next || since != c.since {
			t.Errorf("%s: owes %d, late %d since %q, next %d", name, got.OwedCents, got.LateCents, since, next)
		}
	}
}

// Only the part of the user counts in the budget, and everything takes the limit of the card.
func TestSharedExpenses(t *testing.T) {
	card := uuid.New()
	shared := entry("2027-01", "2026-12-10", -10000, card)
	shared.SharedCents = 6000
	refund := entry("2027-01", "2026-12-12", 2000, card)
	refund.SharedCents = 2000
	paid := entry("2027-01", "2026-12-15", 4000, uuid.New())
	paid.Kind = "repayment"
	entries := []Entry{shared, refund, paid}
	totals, _ := Sum(entries, month("2027-01"), Calendar{DueDay: 1}, nil)
	if totals.Occasional != 4000 || totals.Received != 0 {
		t.Errorf("%+v", totals)
	}
	c := Card{AccountID: card, LimitCents: new(int64(100000))}
	if c.Use(entries, Calendar{DueDay: 1}, nil, day("2026-12-20")); c.InvoiceCents != 8000 || *c.FreeCents != 92000 {
		t.Errorf("%+v", c)
	}
}
