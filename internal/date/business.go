package date

import (
	"slices"
	"time"
)

// NextBusinessDay is the day itself, or the first one after it in which banks work in Brazil. A
// payment that falls due on a weekend or a national holiday can be made then.
func (d Date) NextBusinessDay() Date {
	for d.day.Weekday() == time.Saturday || d.day.Weekday() == time.Sunday || d.bankHoliday() {
		d = d.AddDays(1)
	}
	return d
}

// The national holidays with a fixed date. That of 20 November started in 2024.
var holidays = []string{"01-01", "04-21", "05-01", "09-07", "10-12", "11-02", "11-15", "11-20", "12-25"}

func (d Date) bankHoliday() bool {
	if slices.Contains(holidays, d.String()[5:]) {
		return true
	}
	switch easter(d.Year()).DaysUntil(d) {
	case -48, -47, -2, 60: // both days of Carnival, Good Friday and Corpus Christi, when banks close
		return true
	}
	return false
}

// easter follows the anonymous Gregorian algorithm.
func easter(year int) Date {
	a, b, c := year%19, year/100, year%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return Date{time.Date(year, time.Month(n/31), n%31+1, 0, 0, 0, 0, time.UTC)}
}
