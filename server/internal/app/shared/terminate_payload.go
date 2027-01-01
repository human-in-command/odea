package shared

import (
	"encoding/json"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TerminatePayloadInput holds the session metadata and optional spawn action
// EndReason is mandatory and must be one of the seven written closed codes.
type TerminatePayloadInput struct {
	MachineID  int64
	SessionID  int64
	Tool       string
	SessionKey string
	Code       string
	PID        *int
	CWD        string
	Reason     string
	EndReason  apiv3.SessionEndReason
	HandoffID  int64
	SpawnAct   *domain.Action
}

// Launch-mode parameters when a spawn action with a recorded job exists, else outside_launch
// ones, as the connector contract requires.
func BuildTerminateActionParams(in TerminatePayloadInput) (apiv3.TerminateParameters, error) {
	if !in.EndReason.IsWritten() {
		return apiv3.TerminateParameters{}, fmt.Errorf("build terminate action params: invalid end_reason %q", in.EndReason)
	}
	sessionKey := strings.TrimSpace(in.SessionKey)
	params := apiv3.TerminateParameters{
		MachineID: &in.MachineID,
		SessionID: &in.SessionID,
		Tool:      &in.Tool,
		EndReason: string(in.EndReason),
		HandoffID: max(in.HandoffID, 0),
	}
	if reason := strings.TrimSpace(in.Reason); reason != "" {
		params.Reason = &reason
	}

	var job string
	if in.SpawnAct != nil {
		result := ReadStoredObject(in.SpawnAct.Result)
		job = ExtractResultString(result, "job")
		if sessionKey == "" {
			sessionKey = ExtractResultString(result, "session_key")
		}
	}
	params.SessionKey = &sessionKey

	if in.SpawnAct != nil && job != "" {
		params.Mode = "launch"
		params.Launch = in.SpawnAct.ID
		params.Job = &job
		return params, nil
	}

	params.Mode = "outside_launch"
	hasPID := in.PID != nil && *in.PID > 0
	switch {
	case sessionKey != "":
		params.Via = "key"
	case hasPID:
		params.Via = "pid"
	}
	if hasPID {
		params.PID = *in.PID
	}
	params.CWD = strings.TrimSpace(in.CWD)
	params.Code = strings.TrimSpace(in.Code)
	return params, nil
}

func MarshalTerminateActionParams(in TerminatePayloadInput) ([]byte, error) {
	params, err := BuildTerminateActionParams(in)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal terminate parameters: %w", err)
	}
	return raw, nil
}

// A missing or non-written end_reason is an error, never a default.
func TerminateActionEndReason(act domain.Action) (apiv3.SessionEndReason, error) {
	var p struct {
		EndReason string `json:"end_reason"`
	}
	if len(act.Parameters) > 0 {
		if err := json.Unmarshal(act.Parameters, &p); err != nil {
			return "", fmt.Errorf("parse terminate action %d parameters: %w", act.ID, err)
		}
	}
	r, err := apiv3.ParseSessionEndReason(p.EndReason)
	if err != nil {
		return "", fmt.Errorf("terminate action %d end_reason: %w", act.ID, err)
	}
	if !r.IsWritten() {
		return "", fmt.Errorf("terminate action %d end_reason %q is not a written reason", act.ID, r)
	}
	return r, nil
}

// ExtractResultString reads a non-empty string field from a spawn action
// result, checking top-level keys first and falling back to a nested "data"
// object when present.
func ExtractResultString(result StoredObject, key string) string {
	if v := result.String(key); v != "" {
		return v
	}
	data, _ := StoredValue[StoredObject](result["data"])
	return data.String(key)
}
