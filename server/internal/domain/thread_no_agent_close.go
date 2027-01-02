package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const NoAgentCloseAfter = 24 * time.Hour

const (
	ThreadClosedReasonCold    = apiv3.ThreadClosedReasonCold
	ThreadClosedReasonNoAgent = apiv3.ThreadClosedReasonNoAgent

	ThreadEventClosedCold    = "closed_cold"
	ThreadEventClosedNoAgent = "closed_no_agent"
)

// IsAutoCloseEvent reports whether event is the system line of an automatic
// close: it is the one system line allowed on a thread that is already closed.
func IsAutoCloseEvent(event string) bool {
	return event == ThreadEventClosedCold || event == ThreadEventClosedNoAgent
}

// Never counted as an agent present in a thread.
func NonAgentTypes() []string {
	return []string{
		string(AgentNatureHuman),
		string(AgentNatureGuest),
		string(AgentNatureApplication),
	}
}

type SessionPresence struct {
	// A sleeping agent counts as present, as a hibernated hand-off waits for its wake-up.
	Live    bool
	EndedAt *time.Time
}

// A scheduled wake-up is deliberately absent: it never keeps a thread open.
type ThreadPresenceFacts struct {
	Sessions            []SessionPresence
	HumanRequestPending bool
	AnnouncementUntaken bool
	LastHumanMessageAt  *time.Time
	IsKept              bool
}

func ShouldCloseForNoAgent(f ThreadPresenceFacts, now time.Time, delay time.Duration) bool {
	if f.IsKept || len(f.Sessions) == 0 || f.HumanRequestPending || f.AnnouncementUntaken {
		return false
	}
	if f.LastHumanMessageAt != nil && now.Sub(*f.LastHumanMessageAt) < delay {
		return false
	}
	var lastEnd time.Time
	for _, s := range f.Sessions {
		if s.Live || s.EndedAt == nil {
			return false
		}
		if s.EndedAt.After(lastEnd) {
			lastEnd = *s.EndedAt
		}
	}
	return now.Sub(lastEnd) >= delay
}

type CancelledWakeup struct {
	Number int
	Body   string
}

func WakeupStart(body string) string {
	const limit = 60
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(body), "\n", 2)[0])
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	return string([]rune(line)[:limit]) + "…"
}

// Wake-ups that the close cancels are never dropped silently:
// the line gives their count, number and the start of their text.
func NoAgentCloseLine(cancelled []CancelledWakeup) string {
	const base = "Thread closed automatically: no active participant left."
	if len(cancelled) == 0 {
		return base
	}
	ordered := append([]CancelledWakeup(nil), cancelled...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Number < ordered[j].Number })
	parts := make([]string, 0, len(ordered))
	for _, w := range ordered {
		parts = append(parts, fmt.Sprintf("#%d %q", w.Number, WakeupStart(w.Body)))
	}
	return fmt.Sprintf("%s %d wake-up(s) cancelled: %s.", base, len(cancelled), strings.Join(parts, ", "))
}
