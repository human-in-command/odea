package orchestration

import (
	"encoding/json"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// settleToolUpdateResult replaces what a connector reports for a tool update by
// the closed result, so that no path or command output is stored.
func settleToolUpdateResult(action domain.Action, state string, payload actionResultPayload) (string, actionResultPayload, []byte, error) {
	reportedRaw, err := json.Marshal(payload)
	if err != nil {
		return "", nil, nil, fmt.Errorf("marshal tool update report: %w", err)
	}
	reported, _ := apiv3.DecodeActionParameters[apiv3.ToolUpdateResult](reportedRaw)
	parameters, _ := apiv3.DecodeActionParameters[apiv3.ToolUpdateParameters](action.Parameters)
	state, outcome := domain.ToolUpdateOutcome(state, parameters.VersionBefore, reported)
	raw, err := json.Marshal(outcome)
	if err != nil {
		return "", nil, nil, fmt.Errorf("marshal tool update result: %w", err)
	}
	var settled actionResultPayload
	if err := json.Unmarshal(raw, &settled); err != nil {
		return "", nil, nil, fmt.Errorf("read tool update result: %w", err)
	}
	return state, settled, raw, nil
}
