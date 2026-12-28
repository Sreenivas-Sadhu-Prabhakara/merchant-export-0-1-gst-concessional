package concession

import (
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day written YYYY-MM-DD, or "" for not stated. Arithmetic
// is done on midnight UTC so no time zone or summer-time shift can move a day.
type Date string

// ParseDate reads YYYY-MM-DD. An empty string is the empty Date. Anything else
// that is not a real calendar day (2026-02-30) is refused.
func ParseDate(raw string) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("%q is not a date: use the form 2026-12-31", raw)
	}
	if t.Year() < 2017 || t.Year() > 2100 {
		return "", fmt.Errorf("%s is outside the years this tool works with (the notifications date from October 2017)", s)
	}
	return Date(t.Format("2006-01-02")), nil
}

// DateOf is the calendar day of t in t's own location.
func DateOf(t time.Time) Date { return Date(t.Format("2006-01-02")) }

// Today is the calendar day on this machine's clock, taken at the moment it is
// asked for, never cached.
func Today() Date { return DateOf(time.Now()) }

func (d Date) Zero() bool { return d == "" }

func (d Date) t() time.Time {
	t, _ := time.Parse("2006-01-02", string(d))
	return t
}

// AddDays is the day n days after d.
func (d Date) AddDays(n int) Date {
	if d.Zero() {
		return ""
	}
	return Date(d.t().AddDate(0, 0, n).Format("2006-01-02"))
}

// DaysUntil is the number of days from d to e (negative when e is earlier).
func (d Date) DaysUntil(e Date) int {
	return int(e.t().Sub(d.t()).Hours() / 24)
}

func (d Date) Before(e Date) bool { return string(d) < string(e) }
func (d Date) After(e Date) bool  { return string(d) > string(e) }

// Pretty writes 2026-03-05 as "5 Mar 2026".
func (d Date) Pretty() string {
	if d.Zero() {
		return "not stated"
	}
	return d.t().Format("2 Jan 2006")
}

// Latest is the latest non-empty date given.
func Latest(ds ...Date) Date {
	var out Date
	for _, d := range ds {
		if !d.Zero() && d.After(out) {
			out = d
		}
	}
	return out
}
