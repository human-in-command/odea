package httpx

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// LaunchResultJSON is the wire response for a session launch action.
type LaunchResultJSON struct {
	ID             int64                       `json:"id"`
	State          apiv3.ActionState           `json:"state"`
	Action         apiv3.Action                `json:"action"`
	ActionID       int64                       `json:"action_id"`
	Tool           string                      `json:"tool"`
	Model          string                      `json:"model"`
	Rank           int                         `json:"rank"`
	ThreadID       *int64                      `json:"thread_id,omitempty"`
	BriefMessageID *int64                      `json:"brief_message_id,omitempty"`
	AttachedDocs   []domain.AttachedDocSummary `json:"attached_docs,omitempty"`
	Effort         *string                     `json:"effort,omitempty"`
	LevelFallback  *LevelFallbackJSON          `json:"level_fallback,omitempty"`
	Provider       *string                     `json:"provider,omitempty"`
	AccountLabel   *string                     `json:"account_label,omitempty"`
	TaskContract   *domain.TaskContract        `json:"task_contract,omitempty"`
	// What the data marks say of the thread the session joins.
	Warning *string `json:"warning,omitempty"`
}

// LevelFallbackJSON is present when the requested cognitive level could not be served.
type LevelFallbackJSON struct {
	Requested string `json:"requested"`
	Obtained  string `json:"obtained"`
	Reason    string `json:"reason"`
	Line      string `json:"line"`
}
