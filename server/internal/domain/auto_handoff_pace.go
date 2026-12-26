package domain

import (
	"strings"
	"time"
)

const AutoHandoffsPerOwnerPerMinute = 1
const AutoHandoffPaceInterval = time.Minute / AutoHandoffsPerOwnerPerMinute

type AutoHandoffQueueEntry struct {
	SessionID   int64
	OwnerUserID int64
	QueuedAt    time.Time
	Seq         int64
}

type AutoHandoffTriggerInput struct {
	Enabled         bool
	GlobalThreshold int
	ContextUsed     *int
	ContextMax      *int
	Nature          string
	MetricState     string
	InTurn          bool
}

type AutoHandoffTriggerEval struct {
	Eligible           bool
	SkipReason         string
	EffectiveThreshold int
}

func AutoHandoffPaceWaits(lastOwnerAutoAt *time.Time, now time.Time) bool {
	return lastOwnerAutoAt != nil && now.Before(lastOwnerAutoAt.Add(AutoHandoffPaceInterval))
}

func SessionPresenceIsInTurn(inTurn *bool, activityState, pulseState string) bool {
	if inTurn != nil && *inTurn {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(activityState), "working") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(pulseState), "alive_busy")
}

func EvaluateAutoHandoffTrigger(in AutoHandoffTriggerInput) AutoHandoffTriggerEval {
	effectiveThreshold := AutoHandoffEffectiveThreshold(in.GlobalThreshold, in.ContextMax)
	if !in.Enabled {
		return AutoHandoffTriggerEval{SkipReason: "disabled", EffectiveThreshold: effectiveThreshold}
	}
	if effectiveThreshold <= 0 {
		return AutoHandoffTriggerEval{SkipReason: "no_threshold", EffectiveThreshold: effectiveThreshold}
	}
	nature := strings.ToLower(strings.TrimSpace(in.Nature))
	mState := strings.ToLower(strings.TrimSpace(in.MetricState))
	if in.ContextUsed == nil || nature == "cumulative" || (mState != "" && mState != "ok") {
		return AutoHandoffTriggerEval{SkipReason: "invalid_metric", EffectiveThreshold: effectiveThreshold}
	}
	if *in.ContextUsed < effectiveThreshold {
		return AutoHandoffTriggerEval{SkipReason: "under_threshold", EffectiveThreshold: effectiveThreshold}
	}
	if in.InTurn && float64(*in.ContextUsed) <= AutoHandoffInTurnCap(effectiveThreshold, in.ContextMax) {
		return AutoHandoffTriggerEval{SkipReason: "in_turn", EffectiveThreshold: effectiveThreshold}
	}
	return AutoHandoffTriggerEval{Eligible: true, EffectiveThreshold: effectiveThreshold}
}

func AutoHandoffSessionBlocked(guard AutoHandoffGuard, onCooldown, onRefusalCooldown bool, now time.Time) bool {
	recentAbandon := guard.LastAbandonedAt != nil && now.Before(guard.LastAbandonedAt.Add(time.Hour))
	return guard.SessionEnded || !guard.LaunchedByAgora ||
		AutoHandoffBreakerTripped(guard.AbandonedCount) ||
		guard.HasActiveHandoff || guard.AlreadyRelayed || guard.HasPendingTerminate ||
		recentAbandon || onCooldown || onRefusalCooldown
}
