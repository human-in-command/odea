package domain

import (
	"testing"
	"time"
)

func TestWhatJoinedAThreadBeforeAReaderIsHidden(t *testing.T) {
	t.Parallel()
	entry := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	bound := ThreadItemBound{Since: entry, FirstMessageID: 40}
	for name, tc := range map[string]struct {
		bound    ThreadItemBound
		item     ThreadItem
		isHidden bool
	}{
		"attached before":                              {bound, ThreadItem{JoinedAt: entry.Add(-time.Hour)}, true},
		"attached before, in an old reply":             {bound, ThreadItem{JoinedAt: entry.Add(-time.Hour), MessageID: 39}, true},
		"attached before, shown again":                 {bound, ThreadItem{JoinedAt: entry.Add(-time.Hour), MessageID: 40}, false},
		"attached at the entry":                        {bound, ThreadItem{JoinedAt: entry}, false},
		"attached after":                               {bound, ThreadItem{JoinedAt: entry.Add(time.Hour)}, false},
		"attached after, read from outside the thread": {ThreadItemBound{IsClosed: true}, ThreadItem{JoinedAt: entry.Add(time.Hour), MessageID: 50}, true},
		"read by who has the past":                     {ThreadItemBound{}, ThreadItem{JoinedAt: entry.Add(-time.Hour)}, false},
	} {
		if got := tc.bound.Hides(tc.item); got != tc.isHidden {
			t.Errorf("%s: hidden %v, want %v", name, got, tc.isHidden)
		}
	}
}
