package session

import (
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// SessionToJSON serializes a SessionDetail into its apiv3.Session wire shape.
func SessionToJSON(s domain.SessionDetail) apiv3.Session {
	out := apiv3.Session{
		ID:            s.ID,
		SessionID:     s.ID,
		Code:          s.Code,
		Handle:        s.Handle(),
		Name:          s.AgentName,
		AgentType:     s.AgentType,
		Adapter:       s.Adapter,
		SessionKey:    httpx.NullableStrPtr(s.SessionKey),
		PID:           s.PID,
		Machine:       s.MachineName,
		Repo:          s.Repo,
		Role:          s.Role,
		WakeMode:      s.WakeMode,
		RelaunchState: apiv3.RelaunchState(s.RelaunchState),
		StartedAt:     s.StartedAt.UTC().Format(time.RFC3339Nano),
		LastSeenAt:    s.LastSeenAt.UTC().Format(time.RFC3339Nano),
	}
	if domain.HasJSONValue(s.TaskContract) {
		var parsed any
		if json.Unmarshal(s.TaskContract, &parsed) == nil && parsed != nil {
			out.TaskContract = json.RawMessage(s.TaskContract)
		}
	}
	return out
}

// SessionsToJSON serializes a slice of SessionDetail into apiv3.Session wire shapes.
func SessionsToJSON(list []domain.SessionDetail) []apiv3.Session {
	out := make([]apiv3.Session, 0, len(list))
	for _, s := range list {
		out = append(out, SessionToJSON(s))
	}
	return out
}

// NullableSessionEndReason returns nil for an empty end reason or a typed pointer otherwise.
func NullableSessionEndReason(r apiv3.SessionEndReason) *apiv3.SessionEndReason {
	if r == "" {
		return nil
	}
	return &r
}

func resolvedUsageTool(agentType, adapter string) string {
	if t := strings.TrimSpace(agentType); t != "" {
		return t
	}
	return strings.TrimSpace(adapter)
}
