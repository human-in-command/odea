package domain

import (
	"encoding/json"
	"time"
)

// SessionMeasure is what is stored about one session when a connector tick is
// pushed to the screens.
type SessionMeasure struct {
	SessionID           int64
	AgentType           string
	Model               *string
	LastSeenAt          time.Time
	ContextUsed         *int
	ContextMax          *int
	Nature              *string
	State               *string
	Reason              *string
	MeasuredAt          *time.Time
	MeasuredFor         *time.Time
	CompactionRequested *int64
	// DeclaredByTool is the JSON object of the machine's declared models, keyed by tool.
	DeclaredByTool []byte
}

func declaredModelsFor(byTool []byte, agentType string) []DeclaredModelWindow {
	var tools map[string]json.RawMessage
	if len(byTool) == 0 || json.Unmarshal(byTool, &tools) != nil {
		return nil
	}
	for _, key := range ToolAliases(agentType) {
		if list := ParseDeclaredModelsJSON(tools[key]); len(list) > 0 {
			return list
		}
	}
	return nil
}

// LiveSessionValueOf builds the values the screens apply in place for one session.
func LiveSessionValueOf(now time.Time, m SessionMeasure, inTurn *bool) LiveSessionValue {
	return LiveSessionValue{
		CompactionRequested: m.CompactionRequested,
		Metrics: BuildSessionMetricsView(now, SessionMetricsInput{
			Model:          m.Model,
			AgentType:      m.AgentType,
			ContextUsed:    m.ContextUsed,
			ContextMax:     m.ContextMax,
			Nature:         m.Nature,
			State:          m.State,
			Reason:         m.Reason,
			MeasuredAt:     m.MeasuredAt,
			MeasuredFor:    m.MeasuredFor,
			InTurn:         inTurn,
			LastSeenAt:     &m.LastSeenAt,
			DeclaredModels: declaredModelsFor(m.DeclaredByTool, m.AgentType),
		}),
		SessionID: m.SessionID,
	}
}
