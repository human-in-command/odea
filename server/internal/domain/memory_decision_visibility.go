package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// MemoryDecisionFacts holds what decides whether a caller sees one decision.
type MemoryDecisionFacts struct {
	Source MemoryDecisionSource
	// MessageID is the card's message, or the message a register entry cites;
	// 0 for an entry that cites none.
	MessageID   int64
	ThreadScope string
	// SameOwner: the thread belongs to the caller's user.
	SameOwner bool
	// InCallerProject: the session that posted the decision works in the
	// caller's project.
	InCallerProject bool
}

// MemoryDecisionVisible is the one rule of who sees a decision. A participant
// sees it from its read point; an entry that cites no message cannot be placed
// against a read point and is hidden from a participant that has one. A caller
// that may join the thread but has not sees only the cards of its own project
// in a personal thread of its owner. Everyone else sees nothing.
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

// MemoryProjectMatches reports whether the project filter of a search names
// repo: its display name or its island key, whatever the case. An empty
// filter matches every project.
func MemoryProjectMatches(repo ProjectIndexRepo, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return true
	}
	return strings.EqualFold(filter, repo.DisplayName) || strings.EqualFold(filter, ProjectIslandKey(repo))
}

// compareMemoryDecisionKeys orders decisions as search pages them: most recent
// first to the millisecond (the precision of a cursor), then by id.
func compareMemoryDecisionKeys(a, b MemoryDecision) int {
	if c := b.At.Truncate(time.Millisecond).Compare(a.At.Truncate(time.Millisecond)); c != 0 {
		return c
	}
	if c := cmp.Compare(b.ID, a.ID); c != 0 {
		return c
	}
	return cmp.Compare(b.Source, a.Source)
}

// SortMemoryDecisionPage orders decisions in the order a cursor walks them.
func SortMemoryDecisionPage(ds []MemoryDecision) {
	slices.SortFunc(ds, compareMemoryDecisionKeys)
}

// MemoryDecisionBefore reports whether d comes strictly after the cursor's
// result in a page, results being ordered by time, then kind, then id,
// descending, so that d belongs to a following page.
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
