package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type MemoryDecisionFacts struct {
	Source          MemoryDecisionSource
	MessageID       int64
	ThreadScope     string
	SameOwner       bool
	InCallerProject bool
}

// The one rule of who sees a decision. An entry that cites no message cannot be placed against a read point,
// so it is hidden from a participant that has one.
func MemoryDecisionVisible(access ThreadReadAccess, f MemoryDecisionFacts) bool {
	switch access.Level {
	case ThreadReadParticipant:
		if f.MessageID > 0 {
			return access.CanReadMessage(f.MessageID)
		}
		return access.ReadsFrom == 0
	case ThreadReadFree:
		return f.Source == MemoryDecisionSourceCard &&
			f.ThreadScope == ThreadScopePersonal &&
			f.SameOwner && f.InCallerProject
	default:
		return false
	}
}

func MemoryProjectMatches(repo ProjectIndexRepo, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return true
	}
	return strings.EqualFold(filter, repo.DisplayName) || strings.EqualFold(filter, ProjectIslandKey(repo))
}

// Time is compared to the millisecond: the precision of a cursor.
func compareMemoryDecisionKeys(a, b MemoryDecision) int {
	if c := b.At.Truncate(time.Millisecond).Compare(a.At.Truncate(time.Millisecond)); c != 0 {
		return c
	}
	if c := cmp.Compare(b.ID, a.ID); c != 0 {
		return c
	}
	return cmp.Compare(b.Source, a.Source)
}

func SortMemoryDecisionPage(ds []MemoryDecision) {
	slices.SortFunc(ds, compareMemoryDecisionKeys)
}

func MemoryDecisionBefore(d MemoryDecision, c MemoryCursor) bool {
	at, cursor := d.At.Truncate(time.Millisecond), c.At.Truncate(time.Millisecond)
	if !at.Equal(cursor) {
		return at.Before(cursor)
	}
	if c.Kind != MemoryResultKindDecision {
		return MemoryResultKindDecision < c.Kind
	}
	return d.ID < c.ID
}
