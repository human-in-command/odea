package ui

import (
	"time"

	"odea/server/internal/domain"
)

// Typed JSON payloads and responses for the UI action handlers. Every struct
// mirrors the exact keys and nullability the previous untyped literals
// produced: nullable fields use pointers, optional fields use omitempty.

// TerminateBatchResult is one entry of the terminate-sessions batch results.
type TerminateBatchResult struct {
	SessionID int64              `json:"session_id"`
	OK        bool               `json:"ok"`
	Status    int                `json:"status,omitempty"`
	Code      string             `json:"code,omitempty"`
	Reason    string             `json:"reason,omitempty"`
	State     domain.ActionState `json:"state,omitempty"`
	ActionID  *int64             `json:"action_id,omitempty"`
}

// TerminateBatchResponse is the terminate-sessions batch response.
type TerminateBatchResponse struct {
	Results []TerminateBatchResult `json:"results"`
	Done    int                    `json:"done"`
	Refused int                    `json:"refused"`
}

// HandoffBatchResult is one entry of the handoffs batch results.
type HandoffBatchResult struct {
	SessionID int64               `json:"session_id"`
	OK        bool                `json:"ok"`
	Status    int                 `json:"status,omitempty"`
	Reason    string              `json:"reason,omitempty"`
	Line      string              `json:"line,omitempty"`
	HandoffID *int64              `json:"handoff_id,omitempty"`
	State     domain.HandoffState `json:"state,omitempty"`
}

// HandoffBatchResponse is the handoffs batch response.
type HandoffBatchResponse struct {
	Results []HandoffBatchResult `json:"results"`
	Done    int                  `json:"done"`
	Refused int                  `json:"refused"`
}

// HandoffNoteResponse is the GET handoff-note response.
type HandoffNoteResponse struct {
	ID          int64               `json:"id"`
	SessionID   int64               `json:"session_id"`
	State       domain.HandoffState `json:"state"`
	Body        string              `json:"body"`
	HandoffNote string              `json:"handoff_note"`
	DepositedAt *string             `json:"deposited_at"`
}

// SetSessionRoleResponse is the POST session role response.
type SetSessionRoleResponse struct {
	ID        int64  `json:"id"`
	SessionID int64  `json:"session_id"`
	Code      string `json:"code"`
	Role      string `json:"role"`
}

// SetSessionEffortResponse is the POST session effort response.
type SetSessionEffortResponse struct {
	ID        int64              `json:"id"`
	ActionID  int64              `json:"action_id"`
	State     domain.ActionState `json:"state"`
	SessionID int64              `json:"session_id"`
	Reasoning string             `json:"reasoning"`
}

// CloseActionSeenResponse is the "seen" branch of the close-action response.
type CloseActionSeenResponse struct {
	ID    int64              `json:"id"`
	Type  string             `json:"type"`
	State domain.ActionState `json:"state"`
	Seen  bool               `json:"seen"`
}

// CloseActionResponse is the terminal close-action response.
type CloseActionResponse struct {
	ID         int64              `json:"id"`
	Type       string             `json:"type"`
	State      domain.ActionState `json:"state"`
	FinishedAt string             `json:"finished_at"`
}

// InstallationCodeResponse is the POST installation code response.
type InstallationCodeResponse struct {
	Code      string            `json:"code"`
	ExpiresAt string            `json:"expires_at"`
	ExpiresIn int               `json:"expires_in"`
	Commands  map[string]string `json:"commands"`
	Machine   string            `json:"machine,omitempty"`
}

// actionFinishedAt formats a completion timestamp the way the previous
// untyped literals did (RFC3339Nano, UTC).
func actionFinishedAt(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
