package domain

import (
	"strings"
	"time"
)

type SessionWorkState string

const (
	SessionWorkStateWorking    SessionWorkState = "working"
	SessionWorkStateWaiting    SessionWorkState = "waiting"
	SessionWorkStateBackground SessionWorkState = "background"
	SessionWorkStateIdle       SessionWorkState = "idle"
	SessionWorkStateUnknown    SessionWorkState = "unknown"
)

func AllSessionWorkStates() []SessionWorkState {
	return []SessionWorkState{
		SessionWorkStateWorking, SessionWorkStateWaiting, SessionWorkStateBackground,
		SessionWorkStateIdle, SessionWorkStateUnknown,
	}
}

func (s SessionWorkState) Valid() bool { return inList(s, AllSessionWorkStates()) }

func DecideSessionWorkState(facts PresenceFacts, now time.Time) SessionWorkState {
	activity := ActivityStateUnknown
	if !activityStale(facts, now) {
		activity = ActivityState(NormalizeActivityState(facts.ActivityState))
	}
	switch {
	case activity == ActivityStateWaiting:
		return SessionWorkStateWaiting
	case onlyBackground(facts, now):
		return SessionWorkStateBackground
	case SessionBusy(facts, now) || unseenTurnFlag(facts) || busyPulseFresh(facts, now):
		return SessionWorkStateWorking
	case activity == ActivityStateIdle:
		return SessionWorkStateIdle
	case strings.EqualFold(strings.TrimSpace(facts.Presence), "busy"):
		return SessionWorkStateWorking
	}
	return SessionWorkStateUnknown
}

func onlyBackground(facts PresenceFacts, now time.Time) bool {
	return facts.Background && !activityStale(facts, now)
}

func unseenTurnFlag(facts PresenceFacts) bool {
	return facts.InTurn != nil && *facts.InTurn && facts.LastSeenAt.IsZero()
}

func busyPulseFresh(facts PresenceFacts, now time.Time) bool {
	if !strings.EqualFold(strings.TrimSpace(facts.PulseState), "alive_busy") {
		return false
	}
	ref := facts.LastPulseAt
	if ref == nil && !facts.LastSeenAt.IsZero() {
		ref = &facts.LastSeenAt
	}
	return ref == nil || now.Sub(*ref) <= InTurnBusyWindow
}

// LegacyBackgroundActivity reads the detail text of a connector older than the
// background flag, once, when its report comes in (#2856).
func LegacyBackgroundActivity(state, detail string) bool {
	text := strings.ToLower(strings.TrimSpace(detail))
	switch ActivityState(NormalizeActivityState(state)) {
	case ActivityStateIdle:
		return text == "job de fond" || text == "background job"
	case ActivityStateWorking:
		return text == "background"
	}
	return false
}
