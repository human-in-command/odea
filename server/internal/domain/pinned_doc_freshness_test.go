package domain

import (
	"strings"
	"testing"
	"time"
)

func TestPinnedDocIsStale(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	week := 7 * 24 * time.Hour
	cases := []struct {
		name     string
		age      time.Duration
		messages int
		want     bool
	}{
		{"both thresholds reached", week, 40, true},
		{"old and busy", 3 * week, 500, true},
		{"quiet thread", 3 * week, 39, false},
		{"quiet thread without any message", 3 * week, 0, false},
		{"recent in a busy thread", week - time.Second, 500, false},
		{"neither", time.Hour, 3, false},
	}
	for _, tc := range cases {
		if got := PinnedDocIsStale(now.Add(-tc.age), tc.messages, now); got != tc.want {
			t.Errorf("%s: PinnedDocIsStale = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPinnedDocFreshSince(t *testing.T) {
	pinned := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	later := pinned.Add(24 * time.Hour)
	latest := pinned.Add(48 * time.Hour)
	earlier := pinned.Add(-24 * time.Hour)
	cases := []struct {
		name string
		doc  PinnedDocFreshness
		want time.Time
	}{
		{"pin only", PinnedDocFreshness{PinnedAt: pinned}, pinned},
		{"older content", PinnedDocFreshness{PinnedAt: pinned, ContentUpdatedAt: &earlier}, pinned},
		{"edit resets", PinnedDocFreshness{PinnedAt: pinned, ContentUpdatedAt: &later}, later},
		{"confirmation resets", PinnedDocFreshness{PinnedAt: pinned, ConfirmedAt: &latest, ContentUpdatedAt: &later}, latest},
		{"edit after confirmation", PinnedDocFreshness{PinnedAt: pinned, ConfirmedAt: &later, ContentUpdatedAt: &latest}, latest},
	}
	for _, tc := range cases {
		if got := tc.doc.FreshSince(); !got.Equal(tc.want) {
			t.Errorf("%s: FreshSince = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPinnedDocStaleReminder(t *testing.T) {
	if PinnedDocStaleReminder(5, nil) != nil {
		t.Fatal("no stale document must give no reminder")
	}
	one := PinnedDocStaleReminder(5, []PinnedDocFreshness{{DeckID: 12, Title: "Roadmap"}})
	for _, want := range []string{`#12 "Roadmap"`, "odea doc confirm 5 12", "odea doc edit 5 12.<panel>", "odea doc unpin 5 12"} {
		if !strings.Contains(one.Line, want) {
			t.Errorf("reminder misses %q: %s", want, one.Line)
		}
	}
	two := PinnedDocStaleReminder(5, []PinnedDocFreshness{{DeckID: 12, Title: "Roadmap"}, {DeckID: 15, Title: "Backlog"}})
	for _, want := range []string{"#12", "#15", "odea doc confirm 5 <n>", "odea doc unpin 5 <n>"} {
		if !strings.Contains(two.Line, want) {
			t.Errorf("reminder misses %q: %s", want, two.Line)
		}
	}
}
