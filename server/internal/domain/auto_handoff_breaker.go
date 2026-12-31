package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// The count is derived from the session's abandoned automatic handoff rows.
// A successor session starts at zero, so no reset is needed.
const (
	AutoHandoffMaxAbandons           = 2
	AutoHandoffBreakerIncidentReason = "auto_handoff_breaker_tripped"
)

// A completed handoff already blocks later automatic relays of its session, so the count needs no reset.
// While relays keep failing, each new one follows another abandonment.
func AutoHandoffBreakerTripped(abandonedAutoHandoffs int) bool {
	return abandonedAutoHandoffs >= AutoHandoffMaxAbandons
}

type autoHandoffBreakerDetails struct {
	AbandonedAuto int    `json:"abandoned_auto"`
	Reason        string `json:"reason"`
	SessionCode   string `json:"session_code"`
	SessionID     int64  `json:"session_id"`
}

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
		SessionID:   &sessionID,
		SessionCode: strings.TrimSpace(sessionCode),
		Tool:        strings.TrimSpace(tool),
		Message:     msg,
		Details:     TruncateIncidentDetails(details),
		OccurredAt:  ts,
		CreatedAt:   ts,
	}
}

func HandoffLineAutoSuspended(label string, abandonedAutoHandoffs int) string {
	return fmt.Sprintf(
		"Automatic handoffs for %s are suspended after %d failed attempts.",
		label, abandonedAutoHandoffs,
	)
}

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

// The relay has nothing left to wait for, so it is abandoned at once, not on its deadline.
func LaunchCompletedWithoutSession(actionState string, actionResult []byte) bool {
	return actionState == ActionStateDone && LaunchActionDeclaredSession(actionResult) == ""
}

// Falls back to the whole list so that a suspension is never announced nowhere.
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

func AutoHandoffBreakerLabel(agent, machine, code string, role *string) string {
	label := fmt.Sprintf("%s@%s#%s", agent, machine, code)
	if role != nil && *role != "" {
		label = fmt.Sprintf("%s (%s)", label, *role)
	}
	return label
}
