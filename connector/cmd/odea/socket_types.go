package main

import "encoding/json"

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
	SessionCode string          `json:"session_code,omitempty"`
	Agent       string          `json:"agent,omitempty"`
	Details     json.RawMessage `json:"details,omitempty"`
}
