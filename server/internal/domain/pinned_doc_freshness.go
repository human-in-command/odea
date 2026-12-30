package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	DefaultPinnedDocStaleDays     = 7
	DefaultPinnedDocStaleMessages = 40
	pinnedDocReminderMaxListed    = 5
	pinnedDocReminderTitleMax     = 40
)

type PinnedDocFreshness struct {
	DeckID           int64
	Title            string
	PinnedAt         time.Time
	ConfirmedAt      *time.Time
	ContentUpdatedAt *time.Time
}

func (doc PinnedDocFreshness) FreshSince() time.Time {
	latest := doc.PinnedAt
	for _, candidate := range []*time.Time{doc.ConfirmedAt, doc.ContentUpdatedAt} {
		if candidate != nil && candidate.After(latest) {
			latest = *candidate
		}
	}
	return latest.UTC()
}

func PinnedDocIsOldEnough(freshSince, now time.Time) bool {
	return now.Sub(freshSince) >= time.Duration(DefaultPinnedDocStaleDays)*24*time.Hour
}

func PinnedDocIsStale(freshSince time.Time, messagesSince int, now time.Time) bool {
	return messagesSince >= DefaultPinnedDocStaleMessages && PinnedDocIsOldEnough(freshSince, now)
}

func PinnedDocStaleReminder(threadID int64, stale []PinnedDocFreshness) *ConductReminder {
	if len(stale) == 0 {
		return nil
	}
	shown := stale[:min(len(stale), pinnedDocReminderMaxListed)]
	names := make([]string, 0, len(shown))
	for _, doc := range shown {
		names = append(names, fmt.Sprintf("#%d %q", doc.DeckID, truncateRunes(strings.TrimSpace(doc.Title), pinnedDocReminderTitleMax)))
	}
	list := strings.Join(names, ", ")
	if extra := len(stale) - len(shown); extra > 0 {
		list += fmt.Sprintf(" (+%d more)", extra)
	}
	number := "<n>"
	if len(stale) == 1 {
		number = fmt.Sprint(stale[0].DeckID)
	}
	return &ConductReminder{
		Rule: ConductRulePinnedDocStale,
		Line: fmt.Sprintf(
			"pinned in thread %d and not reviewed for a while: %s. Still right: `odea doc confirm %d %s`; "+
				"outdated: update it (`odea doc edit %d %s.<panel>`); no longer needed: `odea doc unpin %d %s`.",
			threadID, list, threadID, number, threadID, number, threadID, number,
		),
	}
}
