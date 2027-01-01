package domain

import (
	"encoding/json"
	"fmt"
)

type KeptGesture struct {
	Asker   Actor            `json:"-"`
	Follows int64            `json:"-"`
	Given   []GivenAgreement `json:"-"`
	Call    KeptCall         `json:"call"`
	Reason  string           `json:"reason,omitempty"`
	Subject string           `json:"subject,omitempty"`
	Targets []string         `json:"targets,omitempty"`
	NewName string           `json:"new_name,omitempty"`
	NewGoal string           `json:"new_goal,omitempty"`
	Input   json.RawMessage  `json:"input"`
}

func (kept KeptGesture) Stored() (string, error) {
	stored, err := json.Marshal(kept)
	if err != nil {
		return "", fmt.Errorf("write the kept gesture %s: %w", kept.Call, err)
	}
	return string(stored), nil
}

func ReadKeptGesture(stored string) (KeptGesture, error) {
	var kept KeptGesture
	if err := json.Unmarshal([]byte(stored), &kept); err != nil {
		return KeptGesture{}, fmt.Errorf("read a kept gesture: %w", err)
	}
	if !kept.Call.Valid() {
		return KeptGesture{}, fmt.Errorf("read a kept gesture: unknown call %q", kept.Call)
	}
	return kept, nil
}
