package orchestration

import (
	"encoding/json"
	"strings"

	"odea/server/internal/domain"
)

// The fields of both records are in alphabetical order of their JSON keys, the
// order the stored parameters have always been written in.

// handoffParameters is what a handoff stores of the setup of its successor,
// written at the request and read again when the successor is launched.
type handoffParameters struct {
	ApprovedBy     int64                 `json:"approved_by,omitempty"`
	Choice         string                `json:"choice,omitempty"`
	Confirm        bool                  `json:"confirm,omitempty"`
	CreditSwitch   bool                  `json:"credit_switch,omitempty"`
	Depth          int                   `json:"depth"`
	FallbackCredit bool                  `json:"fallback_credit,omitempty"`
	Isolation      string                `json:"isolation,omitempty"`
	Level          string                `json:"level,omitempty"`
	LevelFallback  *domain.LevelFallback `json:"level_fallback,omitempty"`
	Model          string                `json:"model"`
	OriginalBrief  string                `json:"original_brief,omitempty"`
	OriginalRole   string                `json:"original_role,omitempty"`
	Provider       string                `json:"provider,omitempty"`
	Reasoning      string                `json:"reasoning,omitempty"`
	ThreadID       int64                 `json:"thread_id,omitempty"`
	Tool           string                `json:"tool"`
	ToolAccountID  int64                 `json:"tool_account_id,omitempty"`
	ToolChanged    bool                  `json:"tool_changed"`
}

// readHandoffParameters reads stored parameters field by field: a field of
// another type is left empty, the others are kept.
func readHandoffParameters(raw []byte) handoffParameters {
	var p handoffParameters
	_ = json.Unmarshal(raw, &p)
	return p
}

// levelFallback is the recorded fallback, nil without the level asked for.
func (p handoffParameters) levelFallback() *domain.LevelFallback {
	f := p.LevelFallback
	if f == nil || strings.TrimSpace(f.Requested) == "" {
		return nil
	}
	return &domain.LevelFallback{
		Requested: strings.TrimSpace(f.Requested),
		Obtained:  strings.TrimSpace(f.Obtained),
		Reason:    strings.TrimSpace(f.Reason),
	}
}

// successorLaunchParams is the launch of a successor, as the connector reads
// it. Model and HandoffNoteLen are absent when nil, not when empty.
type successorLaunchParams struct {
	AccountKey           string                `json:"account_key,omitempty"`
	AccountLabel         string                `json:"account_label,omitempty"`
	AccountType          string                `json:"account_type,omitempty"`
	ApprovedBy           int64                 `json:"approved_by,omitempty"`
	Brief                string                `json:"brief"`
	Choice               string                `json:"choice,omitempty"`
	CWD                  string                `json:"cwd"`
	FallbackCredit       bool                  `json:"fallback_credit,omitempty"`
	Folder               string                `json:"folder"`
	HandoffID            int64                 `json:"handoff_id"`
	HandoffNoteLen       *int                  `json:"handoff_note_len,omitempty"`
	Instruction          string                `json:"instruction"`
	Isolation            string                `json:"isolation,omitempty"`
	Level                string                `json:"level,omitempty"`
	LevelFallback        *domain.LevelFallback `json:"level_fallback,omitempty"`
	Machine              string                `json:"machine"`
	MachineID            int64                 `json:"machine_id"`
	Model                *string               `json:"model,omitempty"`
	Name                 string                `json:"name"`
	OriginalBrief        string                `json:"original_brief,omitempty"`
	OriginalRole         string                `json:"original_role,omitempty"`
	PredecessorID        int64                 `json:"predecessor_id"`
	PredecessorSessionID int64                 `json:"predecessor_session_id"`
	Provider             string                `json:"provider,omitempty"`
	Reasoning            string                `json:"reasoning,omitempty"`
	Repo                 string                `json:"repo"`
	Repository           string                `json:"repository"`
	Role                 string                `json:"role"`
	ThreadID             int64                 `json:"thread_id,omitempty"`
	Tool                 string                `json:"tool"`
	ToolAccountID        int64                 `json:"tool_account_id,omitempty"`
}

// successorLaunch is what differs from one launch path to another; the rest is
// read from the predecessor.
type successorLaunch struct {
	handoffID     int64
	prep          preparedHandoff
	brief         string
	instruction   string
	originalRole  string
	originalBrief string
}

func newSuccessorLaunchParams(sess domain.SessionDetail, l successorLaunch) successorLaunchParams {
	name := strings.TrimSpace(sess.Role)
	if name == "" {
		name = strings.TrimSpace(sess.AgentName)
	}
	if name == "" {
		name = l.prep.Tool
	}
	return successorLaunchParams{
		Brief:                l.brief,
		CWD:                  sess.CWD,
		Folder:               sess.CWD,
		HandoffID:            l.handoffID,
		Instruction:          l.instruction,
		Machine:              sess.MachineName,
		MachineID:            sess.MachineID,
		Name:                 name,
		OriginalBrief:        strings.TrimSpace(l.originalBrief),
		OriginalRole:         strings.TrimSpace(l.originalRole),
		PredecessorID:        sess.ID,
		PredecessorSessionID: sess.ID,
		Repo:                 sess.Repo,
		Repository:           sess.Repo,
		Role:                 sess.Role,
		Tool:                 l.prep.Tool,
	}
}

// setAccount records the account the successor runs on.
func (p *successorLaunchParams) setAccount(a actionAccount) {
	p.Provider = a.provider
	p.ToolAccountID = a.id
	p.AccountLabel, p.AccountKey, p.AccountType = a.label, a.key, a.accountType
}
