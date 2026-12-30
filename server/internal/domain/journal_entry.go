package domain

import (
	"slices"
	"time"
)

type JournalEntry struct {
	ID           int64
	Kind         JournalKind
	At           time.Time
	ActorLogin   string
	ActorName    string
	Subject      string
	Team         string
	Organization string
	SignIn       *JournalSignIn
}

func MergeJournal(actions, signIns []JournalEntry, limit int) []JournalEntry {
	merged := append(append(make([]JournalEntry, 0, len(actions)+len(signIns)), actions...), signIns...)
	slices.SortStableFunc(merged, func(a, b JournalEntry) int {
		if order := b.At.Compare(a.At); order != 0 {
			return order
		}
		return int(b.ID - a.ID)
	})
	return merged[:min(len(merged), max(limit, 0))]
}
