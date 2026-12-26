package domain

import (
	"strings"
	"time"
)

const HandoffReturnLightStartMaxRatio = 0.50

type SuccessorRecentReturn struct {
	ReturnedAt     *time.Time
	DoneAt         *time.Time
	MinContextUsed *int
}

type HandoffReturnCooldownInput struct {
	ReturnedAt       *time.Time
	DoneAt           *time.Time
	MinContextUsed   *int
	TriggerContext   *int
	TriggerThreshold *int
	Now              time.Time
}

type HandoffReturnCooldownDecision struct {
	Active bool
	Until  time.Time
}

func HandoffSuccessorFilledFromLight(minContextUsed, triggerContext, triggerThreshold *int) bool {
	if minContextUsed == nil || *minContextUsed < 0 {
		return false
	}
	if triggerThreshold == nil || *triggerThreshold <= 0 {
		return false
	}
	if triggerContext == nil || *triggerContext < *triggerThreshold {
		return false
	}
	return float64(*minContextUsed) <= float64(*triggerThreshold)*HandoffReturnLightStartMaxRatio
}

func EvaluateHandoffReturnCooldown(in HandoffReturnCooldownInput) HandoffReturnCooldownDecision {
	ref := in.ReturnedAt
	if ref == nil || ref.IsZero() {
		ref = in.DoneAt
	}
	if ref == nil || ref.IsZero() {
		return HandoffReturnCooldownDecision{}
	}
	until := ref.UTC().Add(HandoffAfterReturn)
	if !in.Now.Before(until) {
		return HandoffReturnCooldownDecision{Active: false, Until: until}
	}
	if HandoffSuccessorFilledFromLight(in.MinContextUsed, in.TriggerContext, in.TriggerThreshold) {
		return HandoffReturnCooldownDecision{Active: false, Until: until}
	}
	return HandoffReturnCooldownDecision{Active: true, Until: until}
}

func AutoHandoffRefusalUntil(now time.Time, baseCooldown time.Duration, guardUntil *time.Time) time.Time {
	until := now.Add(baseCooldown)
	if guardUntil != nil && guardUntil.After(now) && guardUntil.Before(until) {
		return *guardUntil
	}
	return until
}

func SessionMetricFillCandidate(rec SessionMetricRecord) *int {
	if rec.ContextUsed == nil || *rec.ContextUsed < 0 {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(rec.Nature), "cumulative") {
		return nil
	}
	if state := strings.TrimSpace(rec.MetricState); state != "" && !strings.EqualFold(state, "ok") {
		return nil
	}
	v := *rec.ContextUsed
	return &v
}
