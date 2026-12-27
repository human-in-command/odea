package domain

import "time"

// AutoHandoffNotice records a one-time pre-compaction in-turn notice (#2412).
type AutoHandoffNotice struct {
	SessionID          int64
	OwnerUserID        int64
	EffectiveThreshold int
	ContextUsed        int
	NoticedAt          time.Time
}

// AutoHandoffNoticeAction is the closed set of notice state transitions (#2412).
type AutoHandoffNoticeAction string

const (
	AutoHandoffNoticeNone  AutoHandoffNoticeAction = "none"
	AutoHandoffNoticeSend  AutoHandoffNoticeAction = "send"
	AutoHandoffNoticeClear AutoHandoffNoticeAction = "clear"
)

// DecideAutoHandoffNotice evaluates the notice state transition on a metric push (#2412).
func DecideAutoHandoffNotice(
	eval AutoHandoffTriggerEval,
	guard AutoHandoffGuard,
	onCooldown, onRefusalCooldown, postReturnBlocked bool,
	now time.Time,
) AutoHandoffNoticeAction {
	if eval.Eligible {
		return AutoHandoffNoticeNone
	}
	switch eval.SkipReason {
	case "under_threshold", "disabled", "no_threshold":
		return AutoHandoffNoticeClear
	case "in_turn":
		if guard.SessionEnded || guard.HasActiveHandoff || guard.AlreadyRelayed || guard.HasPendingTerminate {
			return AutoHandoffNoticeClear
		}
		if AutoHandoffSessionBlocked(guard, onCooldown, onRefusalCooldown, now) || postReturnBlocked {
			return AutoHandoffNoticeNone
		}
		return AutoHandoffNoticeSend
	default:
		return AutoHandoffNoticeNone
	}
}
