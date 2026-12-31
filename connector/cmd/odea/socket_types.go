package main

import (
	"encoding/json"

	"odea/shared/apiv3"
)

type stopSignalPayload struct {
	For  string `json:"for"`
	Pour string `json:"pour"`
}

type turnsInFlightSignalPayload struct {
	Update string            `json:"update,omitempty"`
	Hints  map[string]string `json:"hints,omitempty"`
}

type suspendSignal struct {
	Reason string `json:"reason,omitempty"`
}

type usageSignal struct {
	Command string            `json:"command"`
	Reason  apiv3.UsageReason `json:"reason,omitempty"`
	Name    string            `json:"name,omitempty"`
	Hints   map[string]string `json:"hints"`
}

type offSignal struct {
	SessionID  int64              `json:"session_id,omitempty"`
	SessionKey string             `json:"session_key,omitempty"`
	Hints      *map[string]string `json:"hints,omitempty"`
}

type shimIncidentSignal struct {
	Kind        string          `json:"kind"`
	Severity    string          `json:"severity"`
	Tool        string          `json:"tool"`
	Message     string          `json:"message"`
	SessionID   int64           `json:"session_id,omitempty"`
	SessionCode string          `json:"session_code,omitempty"`
	Agent       string          `json:"agent,omitempty"`
	Details     json.RawMessage `json:"details,omitempty"`
}
