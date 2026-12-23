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
