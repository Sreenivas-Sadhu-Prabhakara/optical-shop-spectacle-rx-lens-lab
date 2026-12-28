package optical

import (
	"fmt"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// ParseDate reads a calendar date as YYYY-MM-DD. Empty gives "".
func ParseDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return "", fmt.Errorf("%q is not a date: use YYYY-MM-DD", s)
	}
	return t.Format(dateLayout), nil
}

func mustDate(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic("optical: bad stored date " + s)
	}
	return t
}

// DaysBetween is the number of whole days from a to b (negative if b is earlier).
func DaysBetween(a, b string) int {
	return int(mustDate(b).Sub(mustDate(a)).Hours() / 24)
}

// CoveredThrough is the last day a warranty of the given months covers when
// it starts on start. It is the day before the same date that many months
// later; when that date does not exist (31 January plus one month), the
// warranty runs to the last day of that month instead. Go's AddDate would roll
// 31 February into March and quietly give the customer extra days.
func CoveredThrough(start string, months int) string {
	s := mustDate(start)
	y, m := s.Year(), int(s.Month())-1+months
	y += m / 12
	m = m%12 + 1
	lastDay := time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if s.Day() > lastDay {
		return time.Date(y, time.Month(m), lastDay, 0, 0, 0, 0, time.UTC).Format(dateLayout)
	}
	return time.Date(y, time.Month(m), s.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1).Format(dateLayout)
}

// Warranty is the state of one warranty on a given day.
type Warranty struct {
	What     string `json:"what"` // "lens" or "frame"
	Months   int    `json:"months"`
	State    string `json:"state"` // none, not-started, covered, ended
	Through  string `json:"through,omitempty"`
	DaysLeft int    `json:"daysLeft,omitempty"`
	Text     string `json:"text"`
}

// WarrantyOn says where a warranty stands on day asOf. collected is the date
// the customer took the glasses, "" if not yet collected.
func WarrantyOn(what string, months int, collected, asOf string) Warranty {
	w := Warranty{What: what, Months: months}
	title := strings.ToUpper(what[:1]) + what[1:]
	switch {
	case months <= 0:
		w.State, w.Text = "none", "No "+what+" warranty recorded on this job"
	case collected == "":
		w.State, w.Text = "not-started", fmt.Sprintf("The %d-month %s warranty starts on the day of collection: not collected yet", months, what)
	default:
		w.Through = CoveredThrough(collected, months)
		left := DaysBetween(asOf, w.Through)
		if left >= 0 {
			w.State, w.DaysLeft = "covered", left
			w.Text = fmt.Sprintf("%s warranty (%d months from collection on %s) covers through %s: %d days left on %s", title, months, collected, w.Through, left, asOf)
		} else {
			w.State = "ended"
			w.Text = fmt.Sprintf("%s warranty (%d months from collection on %s) ended after %s", title, months, collected, w.Through)
		}
	}
	return w
}
