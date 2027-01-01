package messaging

import (
	"context"
	"time"
)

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

type SessionListRaw struct {
	ID            int64
	Code          string
	Role          string
	Model         *string
	ToolAccountID *int64
	Provider      string
	AccountLabel  string
}

type ThreadIdentityLookupRepository interface {
	ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]AgentIdentityRaw, error)
	ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]SessionRuntimeRaw, error)
	ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]SessionListRaw, error)
}
