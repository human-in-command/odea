package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type ParentOutageNoticeLineInput struct {
	ChildLabel string
	Cause      UnavailableCause
	ResetsAt   *time.Time
	ThreadIDs  []int64
}

func BuildParentOutageNoticeLine(input ParentOutageNoticeLineInput) string {
	label := strings.TrimSpace(input.ChildLabel)
	if label == "" {
		label = "spawned session"
	}
	causeText := parentOutageCauseText(input.Cause)
	detail := causeText
	if input.ResetsAt != nil && !input.ResetsAt.IsZero() {
		detail += ", resumes " + input.ResetsAt.UTC().Format("15:04 UTC")
	}
	threadPart := formatParentOutageThreads(input.ThreadIDs)
	line := fmt.Sprintf("Child %s will not answer (%s)%s; check odea pulse or relaunch.", label, detail, threadPart)
	if utf8.RuneCountInString(line) <= BreadcrumbLineMax {
		return line
	}
	return TruncateRunes(line, BreadcrumbLineMax-3) + "..."
}

func parentOutageCauseText(cause UnavailableCause) string {
	switch cause {
	case UnavailableCauseSuspended:
		return "subscription suspended"
	case UnavailableCauseExhausted:
		return "credit exhausted"
	case UnavailableCauseLaunchFailures:
		return "repeated launch failures"
	case UnavailableCauseTurnCut:
		return "turn cut by usage limit"
	default:
		return "subscription unavailable"
	}
}

func formatParentOutageThreads(threadIDs []int64) string {
	if len(threadIDs) == 0 {
		return ""
	}
	seen := make(map[int64]struct{}, len(threadIDs))
	parts := make([]string, 0, 3)
	for _, id := range threadIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		parts = append(parts, fmt.Sprintf("#%d", id))
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " in " + strings.Join(parts, ",")
}
