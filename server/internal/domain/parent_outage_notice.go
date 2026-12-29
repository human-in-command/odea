package domain

import (
	"strings"
	"time"
)

type ParentOutageNoticeDecision struct {
	Notify     bool
	EpisodeKey string
}

func DecideParentOutageNotice(input ParentOutageNoticeInput) ParentOutageNoticeDecision {
	if !input.HasParentSession || input.ChildEnded {
		return ParentOutageNoticeDecision{}
	}
	switch input.Cause {
	case UnavailableCauseSuspended:
	case UnavailableCauseExhausted, UnavailableCauseLaunchFailures, UnavailableCauseTurnCut:
		if !input.BlockingOpenRequest {
			return ParentOutageNoticeDecision{}
		}
	default:
		return ParentOutageNoticeDecision{}
	}
	episode := strings.TrimSpace(input.EpisodeKey)
	if episode == "" || input.NotifiedEpisodeKey == episode {
		return ParentOutageNoticeDecision{}
	}
	return ParentOutageNoticeDecision{
		Notify:     true,
		EpisodeKey: episode,
	}
}

func ParentOutageEpisodeKey(
	cause UnavailableCause,
	resetsAt, suspendedAt, turnCutAt *time.Time,
	now time.Time,
) string {
	switch cause {
	case UnavailableCauseSuspended:
		if suspendedAt != nil && !suspendedAt.IsZero() {
			return "suspended:" + suspendedAt.UTC().Format(time.RFC3339)
		}
		return "suspended:" + now.UTC().Format("2006-01-02")
	case UnavailableCauseExhausted:
		if resetsAt != nil && !resetsAt.IsZero() {
			return "exhausted:" + resetsAt.UTC().Round(time.Hour).Format(time.RFC3339)
		}
		return "exhausted:" + now.UTC().Format("2006-01-02")
	case UnavailableCauseTurnCut:
		if turnCutAt != nil && !turnCutAt.IsZero() {
			return "turn_cut:" + turnCutAt.UTC().Format(time.RFC3339)
		}
		if resetsAt != nil && !resetsAt.IsZero() {
			return "turn_cut:" + resetsAt.UTC().Round(time.Hour).Format(time.RFC3339)
		}
		return "turn_cut:" + now.UTC().Format("2006-01-02")
	case UnavailableCauseLaunchFailures:
		return "launch_failures"
	default:
		return ""
	}
}
