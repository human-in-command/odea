package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// AutoHandoffMaxAbandons is the number of abandoned automatic handoffs after
// which a session receives no further automatic relays. The count is derived
// from the session's abandoned rows in handoffs (trigger_kind = 'auto'): a
// successor session starts with its own count at zero, so no reset is needed.
const (
	AutoHandoffMaxAbandons           = 2
	AutoHandoffBreakerIncidentReason = "auto_handoff_breaker_tripped"
)

// AutoHandoffBreakerTripped reports whether a session that abandoned
// abandonedAutoHandoffs automatic relays must stop receiving new ones. A
// completed handoff already blocks later automatic relays for its session,
// so the count needs no reset: while relays keep failing, every new one
// follows another abandonment.
func AutoHandoffBreakerTripped(abandonedAutoHandoffs int) bool {
	return abandonedAutoHandoffs >= AutoHandoffMaxAbandons
}

// autoHandoffBreakerDetails is the record of an incident that suspends the
// automatic handoffs of a session.
type autoHandoffBreakerDetails struct {
	AbandonedAuto int    `json:"abandoned_auto"`
	Reason        string `json:"reason"`
	SessionCode   string `json:"session_code"`
	SessionID     int64  `json:"session_id"`
}

// BuildAutoHandoffBreakerIncident constructs the persisted incident emitted
// when the automatic-succession circuit breaker suspends a session.
func BuildAutoHandoffBreakerIncident(
	sessionID int64,
	ownerUserID *int64,
	machine, agent, sessionCode, tool, label string,
	abandonedAutoHandoffs int,
	now time.Time,
) ConnectorIncident {
	msg := TruncateIncidentMessage(HandoffLineAutoSuspended(label, abandonedAutoHandoffs))
	details, _ := json.Marshal(autoHandoffBreakerDetails{
		AbandonedAuto: abandonedAutoHandoffs,
		Reason:        AutoHandoffBreakerIncidentReason,
		SessionCode:   strings.TrimSpace(sessionCode),
		SessionID:     sessionID,
	})
	ts := now.UTC()
	return ConnectorIncident{
		Kind:        IncidentKindAutoHandoffSuspended,
		Severity:    IncidentSeverityError,
		Machine:     strings.TrimSpace(machine),
		OwnerUserID: ownerUserID,
		Agent:       strings.TrimSpace(agent),
		SessionCode: strings.TrimSpace(sessionCode),
		Tool:        strings.TrimSpace(tool),
		Message:     msg,
		Details:     TruncateIncidentDetails(details),
		OccurredAt:  ts,
		CreatedAt:   ts,
	}
}

// HandoffLineAutoSuspended builds the system line posted in a session's
// threads when its automatic handoffs are suspended after repeated failures.
func HandoffLineAutoSuspended(label string, abandonedAutoHandoffs int) string {
	return fmt.Sprintf(
		"Automatic handoffs for %s are suspended after %d failed attempts.",
		label, abandonedAutoHandoffs,
	)
}

// LaunchActionDeclaredSession extracts the session identifier that a launch
// action reported in its result, as text. It returns "" when the result
// carries none: the launch produced no session to relay to.
func LaunchActionDeclaredSession(actionResult []byte) string {
	trimmed := bytes.TrimSpace(actionResult)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var res struct {
		SessionID any `json:"session_id"`
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&res); err != nil {
		return ""
	}
	switch v := res.SessionID.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	default:
		return ""
	}
}

// LaunchCompletedWithoutSession reports whether a finished launch action
// failed its handoff by never declaring a successor session: the relay has
// nothing left to wait for and must be abandoned at once, not on its
// deadline.
func LaunchCompletedWithoutSession(actionState string, actionResult []byte) bool {
	return actionState == ActionStateDone && LaunchActionDeclaredSession(actionResult) == ""
}

// HandoffAlertThreads returns the threads the suspension alert is posted to:
// the origin thread when it is among the open threads, otherwise the whole
// list so the suspension is never announced nowhere.
func HandoffAlertThreads(openThreads []int64, originThreadID int64) []int64 {
	if originThreadID > 0 {
		for _, t := range openThreads {
			if t == originThreadID {
				return []int64{t}
			}
		}
	}
	return openThreads
}

// AutoHandoffBreakerLabel names a suspended session, with its role if it has one.
func AutoHandoffBreakerLabel(agent, machine, code string, role *string) string {
	label := fmt.Sprintf("%s@%s#%s", agent, machine, code)
	if role != nil && *role != "" {
		label = fmt.Sprintf("%s (%s)", label, *role)
	}
	return label
}
