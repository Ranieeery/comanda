// Package date has a calendar day. A time zone would move some purchases to the day before.
package date

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

type Date struct{ day time.Time }

func Parse(s string) (Date, error) {
	day, err := time.Parse(time.DateOnly, s)
	return Date{day}, err
}

func (d Date) String() string         { return d.day.Format(time.DateOnly) }
func (d Date) Year() int              { return d.day.Year() }
func (d Date) Day() int               { return d.day.Day() }
func (d Date) DaysUntil(end Date) int { return int(end.day.Sub(d.day) / (24 * time.Hour)) }
func (d Date) AddDays(n int) Date     { return Date{d.day.AddDate(0, 0, n)} }

// AddMonths keeps the day, or uses the last one of a shorter month: 31 January becomes 28 February.
func (d Date) AddMonths(n int) Date {
	first := time.Date(d.day.Year(), d.day.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return Date{first.AddDate(0, 0, min(d.day.Day(), last)-1)}
}

func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func (d *Date) UnmarshalText(text []byte) (err error) {
	*d, err = Parse(string(text))
	return err
}

func (d Date) DateValue() (pgtype.Date, error) { return pgtype.Date{Time: d.day, Valid: true}, nil }

func (d *Date) ScanDate(v pgtype.Date) error {
	d.day = v.Time
	return nil
}

func (d Date) Before(other Date) bool { return d.day.Before(other.day) }
func (d Date) IsZero() bool           { return d.day.IsZero() }
func (d Date) Month() Month           { return Month{Date{d.day.AddDate(0, 0, 1-d.day.Day())}} }

// Month is written as 2026-12, and stored as its first day.
type Month struct{ first Date }

func ParseMonth(s string) (Month, error) {
	first, err := Parse(s + "-01")
	return Month{first}, err
}

func (m Month) First() Date         { return m.first }
func (m Month) Add(n int) Month     { return Month{m.first.AddMonths(n)} }
func (m Month) Before(o Month) bool { return m.first.Before(o.first) }
func (m Month) String() string      { return m.first.String()[:7] }

// Day is the given day of the month, or the last one of a shorter month.
func (m Month) Day(day int) Date {
	last := m.first.AddMonths(1).AddDays(-1)
	return m.first.AddDays(min(day, last.day.Day()) - 1)
}

func (m Month) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func (m *Month) UnmarshalText(text []byte) (err error) {
	*m, err = ParseMonth(string(text))
	return err
}

func (m Month) DateValue() (pgtype.Date, error) { return m.first.DateValue() }
func (m *Month) ScanDate(v pgtype.Date) error   { return m.first.ScanDate(v) }
