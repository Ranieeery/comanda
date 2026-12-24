package budget

import (
	"testing"
	"uuid"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

func day(s string) date.Date {
	d, err := date.Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

func month(s string) date.Month {
	m, err := date.ParseMonth(s)
	if err != nil {
		panic(err)
	}
	return m
}

// The invoices of Nubank that fall due on the first of the month.
var nubank = Calendar{DueDay: 1}

func TestCalendar(t *testing.T) {
	moved := Calendar{DueDay: 1, Known: map[date.Month]date.Date{month("2027-01"): day("2026-12-22")}}
	for _, c := range []struct {
		name                  string
		calendar              Calendar
		day, cycle, from, end string
	}{
		{"before the closing", nubank, "2026-12-24", "2027-01", "2026-11-24", "2026-12-24"},
		{"closing day", nubank, "2026-12-25", "2027-02", "2026-12-25", "2027-01-24"},
		{"opening day", nubank, "2026-11-24", "2027-01", "2026-11-24", "2026-12-24"},
		{"short month", nubank, "2027-02-22", "2027-04", "2027-02-22", "2027-03-24"}, // 1 March is 7 days after 22 February
		{"moved closing", moved, "2026-12-22", "2027-02", "2026-12-22", "2027-01-24"},
		{"before the moved closing", moved, "2026-12-21", "2027-01", "2026-11-24", "2026-12-21"},
		{"due in the middle", Calendar{DueDay: 20}, "2027-01-12", "2027-01", "2026-12-13", "2027-01-12"},
		{"due on the last day", Calendar{DueDay: 31}, "2027-02-20", "2027-02", "2027-01-24", "2027-02-20"},
		{"without a card", Calendar{}, "2026-12-31", "2027-01", "2026-12-01", "2026-12-31"},
	} {
		got := c.calendar.Of(day(c.day))
		if got != month(c.cycle) || c.calendar.From(got) != day(c.from) || c.calendar.To(got) != day(c.end) {
			t.Errorf("%s: %s, from %s to %s", c.name, got, c.calendar.From(got), c.calendar.To(got))
		}
	}

	// Every day belongs to exactly one cycle, and the cycles come one after the other.
	for _, calendar := range []Calendar{nubank, moved, {}, {DueDay: 7}, {DueDay: 15}, {DueDay: 31}} {
		last := calendar.Of(day("2026-01-01"))
		for d := day("2026-01-01"); d.Before(day("2028-04-01")); d = d.AddDays(1) {
			cycle := calendar.Of(d)
			if d.Before(calendar.From(cycle)) || calendar.To(cycle).Before(d) || (cycle != last && cycle != last.Add(1)) {
				t.Fatalf("due %d: %s is in %s", calendar.DueDay, d, cycle)
			}
			last = cycle
		}
	}
}

// The day of the card moves to a business day, and the closing stays.
func TestDueDate(t *testing.T) {
	for _, c := range []struct {
		dueDay             int
		cycle, due, closes string
	}{
		{1, "2026-12", "2026-12-01", "2026-11-24"}, {1, "2027-01", "2027-01-04", "2026-12-25"},
		{1, "2027-05", "2027-05-03", "2027-04-24"}, {31, "2027-07", "2027-08-02", "2027-07-24"},
		{0, "2027-01", "2027-01-01", "2027-01-01"}, // without a card, only the start of the next month
	} {
		calendar := Calendar{DueDay: c.dueDay}
		if due, closes := calendar.Due(month(c.cycle)), calendar.Closes(month(c.cycle)); due != day(c.due) || closes != day(c.closes) {
			t.Errorf("day %d of %s: due %s, closes %s", c.dueDay, c.cycle, due, closes)
		}
	}
}

func TestInvoicePeriod(t *testing.T) {
	for _, c := range []struct {
		from, to string
		cycle    string
	}{
		{"2026-11-24", "2026-12-25", "2027-01"}, {"2027-01-25", "2027-02-22", "2027-03"},
		{"2026-12-01", "2026-12-21", ""}, {"2026-01-01", "2026-12-31", ""},
	} {
		cycle, ok := Invoice(day(c.from), day(c.to))
		if ok != (c.cycle != "") || (ok && cycle != month(c.cycle)) {
			t.Errorf("%s to %s: %s, %v", c.from, c.to, cycle, ok)
		}
	}
}

func entry(cycle, on string, cents int64, account uuid.UUID) Entry {
	e := Entry{Cycle: month(cycle), Date: day(on), AmountCents: cents, Kind: statement.Expense, AccountID: account}
	if cents > 0 {
		e.Kind = statement.Refund
	}
	return e
}

// The example of the approved prototype: 4800 - 800 - 1930 - 412 - 573.40 = 1084.60.
func TestLeft(t *testing.T) {
	rent, power, old := uuid.New(), uuid.New(), uuid.New()
	fixed := []Fixed{
		{ID: rent, Name: "Aluguel", AmountCents: 175000, Day: 5},
		{ID: power, Name: "Luz", AmountCents: 20000, Day: 10, Estimated: true},
		{ID: old, Name: "Academia que acabou", Day: 1},
	}
	of := func(e Entry, change func(*Entry)) Entry { change(&e); return e }
	entries := []Entry{
		entry("2027-01", "2026-12-20", -60000, uuid.UUID{}),
		entry("2027-01", "2026-12-21", 2660, uuid.UUID{}),                                              // a refund gives back
		of(entry("2027-01", "2026-12-08", -18000, uuid.UUID{}), func(e *Entry) { e.FixedID = &power }), // less than estimated
		of(entry("2027-01", "2026-11-24", -41200, uuid.UUID{}), func(e *Entry) { e.Installment, e.Expected = true, true }),
		of(entry("2027-01", "2026-12-10", -250000, uuid.UUID{}), func(e *Entry) { e.Kind = statement.Transfer }),
		of(entry("2027-01", "2026-12-05", 480000, uuid.UUID{}), func(e *Entry) { e.Kind = statement.Income }),
		entry("2027-02", "2026-12-26", -99999, uuid.UUID{}), // of the next cycle
	}
	totals, got := Sum(entries, month("2027-01"), nubank, fixed)
	if want := (Totals{Fixed: 193000, Installments: 41200, Occasional: 57340, Received: 480000}); totals != want {
		t.Errorf("totals %+v, want %+v", totals, want)
	}
	if left := (Plan{IncomeCents: 480000, SaveCents: 80000}).Left(totals); left != 108460 {
		t.Errorf("left %d", left)
	}
	if len(got) != 2 || got[0].PaidCents != nil || got[0].Date != day("2026-12-05") || *got[1].PaidCents != 18000 || got[1].Date != day("2026-12-08") {
		t.Errorf("fixed %+v", got)
	}
	if fixed[1].PaidCents != nil {
		t.Error("the list of the caller changed")
	}
}

func TestDayOfAFixedExpense(t *testing.T) {
	for _, c := range []struct {
		cycle string
		day   int
		want  string
	}{
		{"2027-01", 24, "2026-11-24"}, {"2027-01", 30, "2026-11-30"}, {"2027-01", 31, "2026-11-30"}, {"2027-01", 5, "2026-12-05"},
		{"2027-02", 24, "2027-01-24"}, {"2027-02", 25, "2026-12-25"}, {"2027-04", 24, "2027-02-24"},
	} {
		if got := dayIn(nubank, month(c.cycle), c.day); got != day(c.want) {
			t.Errorf("day %d of %s is %s, want %s", c.day, c.cycle, got, c.want)
		}
	}
}

func TestCardLimit(t *testing.T) {
	id := uuid.New()
	limit := int64(500000)
	payment := entry("2027-02", "2026-12-30", 100000, id)
	payment.Kind = statement.Transfer
	entries := []Entry{
		entry("2027-01", "2026-12-20", -173290, id), // closed on 25 December, due on 1 January
		entry("2027-02", "2026-12-26", -20000, id),
		entry("2027-03", "2027-01-25", -18900, id), entry("2027-04", "2027-02-22", -18900, id),
		entry("2027-02", "2026-12-26", -77777, uuid.New()),
	}
	for name, c := range map[string]struct {
		today    string
		paid     bool
		previous int64
	}{
		"closed and not paid": {"2026-12-28", false, 173290}, "partly paid": {"2026-12-31", true, 73290},
		"on the holiday": {"2027-01-01", false, 173290}, "on the due date": {"2027-01-04", false, 173290}, "after it, assumed as paid": {"2027-01-05", false, 0},
	} {
		all := entries
		if c.paid {
			all = append(all, payment)
		}
		card := Card{AccountID: id, LimitCents: &limit}
		card.Use(all, nubank, nil, day(c.today))
		if card.ClosedCents != c.previous || card.InvoiceCents != 20000 || card.FutureCents != 2*18900 || *card.FreeCents != limit-c.previous-20000-2*18900 || card.Closes != day("2027-01-25") || card.Due != day("2027-02-01") {
			t.Errorf("%s: %+v, free %d", name, card, *card.FreeCents)
		}
	}
	card := Card{AccountID: id}
	if card.Use(entries, nubank, nil, day("2026-12-28")); card.FreeCents != nil {
		t.Error("a free limit without knowing the limit")
	}
}

func TestOutflows(t *testing.T) {
	cardID, bank := uuid.New(), uuid.New()
	today := day("2026-12-28")
	entries := []Entry{
		entry("2027-01", "2026-12-20", -100000, cardID), entry("2027-02", "2026-12-26", -20000, cardID), entry("2027-03", "2027-01-25", -18900, cardID),
	}
	course := entry("2027-02", "2027-01-10", -30000, bank)
	course.Installment, course.Expected, course.Description = true, true, "Curso"
	entries = append(entries, course)

	card := Card{AccountID: cardID, Name: "Cartão"}
	card.Use(entries, nubank, nil, today)
	list := []Fixed{
		{ID: uuid.New(), Name: "Aluguel", AmountCents: 150000, Day: 5, AccountID: &bank},
		{ID: uuid.New(), Name: "Luz", AmountCents: 20000, Day: 10, AccountID: &bank, Estimated: true},
		{ID: uuid.New(), Name: "Streaming", AmountCents: 4000, Day: 15, AccountID: &cardID},
	}
	paid := entry("2027-02", "2026-12-27", -21000, bank)
	paid.FixedID = &list[1].ID
	_, now := Sum(append(entries, paid), month("2027-02"), nubank, list)
	_, next := Sum(entries, month("2027-03"), nubank, list)

	want := []struct {
		date, name string
		cents      int64
		final      bool
	}{
		{"2027-01-04", "Cartão", 100000, true}, // the first is a holiday, and then comes the weekend
		{"2027-01-05", "Aluguel", 150000, true},
		{"2027-01-10", "Curso", 30000, true},
		{"2027-02-01", "Cartão", 24000, false}, // the open invoice and the streaming to come
		{"2027-02-05", "Aluguel", 150000, true},
		{"2027-02-10", "Luz", 20000, false},
		{"2027-03-01", "Cartão", 22900, false},
	}
	got := Outflows(entries, []Card{card}, map[uuid.UUID]Calendar{cardID: nubank}, nubank, [2][]Fixed{now, next}, today)
	if len(got) != len(want) {
		t.Fatalf("%d outflows: %+v", len(got), got)
	}
	for i, w := range want {
		if g := got[i]; g.Date != day(w.date) || g.Name != w.name || g.AmountCents != w.cents || g.Final != w.final {
			t.Errorf("%d: %+v, want %+v", i, g, w)
		}
	}
}

func TestAnotherDueDayNamesTheInvoicesAgain(t *testing.T) {
	today := day("2026-12-23")
	for _, c := range []struct{ from, to, want int }{
		{31, 1, 1},  // closes on 24 December, and now on the 25th for 1 January
		{1, 31, -1}, // and back
		{1, 5, 0},
		{10, 15, 0},
		{0, 20, 0}, // the calendar month of December ends on 1 January
		{0, 31, -1},
		{28, 0, 1},
	} {
		if got := Shift(Calendar{DueDay: c.from}, Calendar{DueDay: c.to}, today); got != c.want {
			t.Errorf("from %d to %d: %d, want %d", c.from, c.to, got, c.want)
		}
	}
	due := Calendar{DueDay: 31}
	if due.Disagrees(month("2027-02"), day("2027-02-21")) || !due.Disagrees(month("2027-01"), day("2026-12-25")) {
		t.Error("the statement should correct only a due day that is wrong")
	}
}
