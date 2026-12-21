package messaging

import (
	"context"
	"time"
)

// AgentIdentityRaw holds raw database fields for an agent identity row.
type AgentIdentityRaw struct {
	AgentID          int64
	Name             string
	DisplayName      string
	Machine          string
	AgentType        string
	Repo             string
	Handle           string
	OwnerUserID      int64
	OwnerDisplayName string
}

// SessionRuntimeRaw holds raw runtime fields for a session row.
type SessionRuntimeRaw struct {
	ID              int64
	Code            string
	Role            string
	MachineID       int64
	AgentType       string
	EndedAt         *time.Time
	LastSeenAt      time.Time
	Model           *string
	Reasoning       *string
	Deliverer       *string
	DelivererAt     *time.Time
	HeartbeatAt     *time.Time
	Caps            []byte
	CtxUsed         *int
	CtxMax          *int
	MNature         *string
	MState          *string
	MReason         *string
	MMeasuredAt     *time.Time
	MMeasuredFor    *time.Time
	DeliveryBlocked string
	ToolAccountID   *int64
	Provider        string
	AccountLabel    string
}

// SessionListRaw holds lightweight session fields needed for thread lists.
type SessionListRaw struct {
	ID            int64
	Code          string
	Role          string
	Model         *string
	ToolAccountID *int64
	Provider      string
	AccountLabel  string
}

// ThreadIdentityLookupRepository loads raw agent and session rows for thread views.
type ThreadIdentityLookupRepository interface {
	ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]AgentIdentityRaw, error)
	ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]SessionRuntimeRaw, error)
	ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]SessionListRaw, error)
}
