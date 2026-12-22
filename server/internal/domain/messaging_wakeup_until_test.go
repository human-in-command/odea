package domain

import (
	"testing"
	"time"
)

// The --until values are the examples of the help of `odea wake`
// (connector/grammar/threads.json), and the same form with a day above 12.
func TestWakeupUntilAcceptsTheFormsShownInTheHelp(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, loc)

	for _, c := range []struct {
		until string
		want  time.Time
	}{
		{"18:00", time.Date(2026, 9, 1, 18, 0, 0, 0, loc)},
		{"09/10", time.Date(2026, 10, 9, 23, 59, 59, 0, loc)},
		{"09/10 18:00", time.Date(2026, 10, 9, 18, 0, 0, 0, loc)},
		{"3h", now.Add(3 * time.Hour)},
		{"2y", now.Add(2 * 365 * 24 * time.Hour)},
		{"24/12 12:00", time.Date(2026, 12, 24, 12, 0, 0, 0, loc)},
		{"24/12/2027", time.Date(2027, 12, 24, 23, 59, 59, 0, loc)},
		{"01/09", time.Date(2026, 9, 1, 23, 59, 59, 0, loc)},
		{"24/08", time.Date(2027, 8, 24, 23, 59, 59, 0, loc)},
	} {
		got, ok := parseWakeupUntil(c.until, loc, now, now.UTC())
		if !ok || !got.Equal(c.want) {
			t.Errorf("until %q: got %v (accepted %v), want %v", c.until, got, ok, c.want)
		}
	}
}
