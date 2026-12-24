package date

import "testing"

func TestNextBusinessDay(t *testing.T) {
	for from, want := range map[string]string{
		"2026-12-01": "2026-12-01", "2027-08-01": "2027-08-02", "2027-01-01": "2027-01-04", "2026-12-25": "2026-12-28",
		"2027-02-08": "2027-02-10", "2027-03-26": "2027-03-29", "2027-05-27": "2027-05-28", // Carnival, Good Friday and Corpus Christi
		"2028-02-28": "2028-03-01", "2028-04-14": "2028-04-17", "2028-06-15": "2028-06-16", // Easter of a leap year
		"2026-11-20": "2026-11-23", "2027-09-07": "2027-09-08", "2027-04-21": "2027-04-22",
	} {
		day, err := Parse(from)
		if err != nil {
			t.Fatal(err)
		}
		if got := day.NextBusinessDay().String(); got != want {
			t.Errorf("after %s comes %s, want %s", from, got, want)
		}
	}
}

func TestAddMonths(t *testing.T) {
	for _, c := range []struct {
		from   string
		months int
		want   string
	}{
		{"2026-12-05", 1, "2027-01-05"}, {"2027-01-31", 1, "2027-02-28"}, {"2028-01-31", 1, "2028-02-29"},
		{"2027-01-31", 2, "2027-03-31"}, {"2027-01-15", -1, "2026-12-15"}, {"2026-11-25", 11, "2027-10-25"},
	} {
		from, err := Parse(c.from)
		if err != nil {
			t.Fatal(err)
		}
		if got := from.AddMonths(c.months).String(); got != c.want {
			t.Errorf("%s plus %d months is %s, want %s", c.from, c.months, got, c.want)
		}
	}
}
