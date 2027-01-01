package ui

import (
	"context"
	"time"
)

type ThreadPermissionRow struct {
	ID             int64
	RequestID      string
	SessionID      int64
	Kind           string
	Tool           string
	InputRaw       []byte
	InputTruncated bool
	InputSHA256    string
	OptionsRaw     []byte
	State          string
	Since          *time.Time
	ExpiresOn      *time.Time
	CreatedAt      time.Time
	SessionCode    string
	SessionRole    *string
	Handle         string
	AgentType      string
	Repo           string
	Machine        string
}

type CreateReconnectStreamParams struct {
	ID          string
	OwnerUserID int64
	MachineID   *int64
	CardID      int64
	Tool        string
	Now         time.Time
	ExpiresAt   time.Time
}

type ReconnectStreamView struct {
	ID           string
	Tool         string
	Step         string
	URL          *string
	UserCode     *string
	AwaitingCode bool
	Message      *string
	ExpiresAt    time.Time
}

type CompactSessionRow struct {
	Code        string
	Role        *string
	AgentName   string
	MachineID   int64
	OwnerUserID int64
	EndedAt     *time.Time
	ContextUsed *int
	ContextMax  *int
}

type CompactActionRow struct {
	ID          int64
	Type        string
	State       string
	RequestedAt time.Time
	Parameters  []byte
}

type CreateCompactActionParams struct {
	ActionType      string
	SessionID       int64
	OriginThreadID  *int64
	RequesterHandle string
	Parameters      []byte
	RequestedAt     time.Time
}

type UIThreadPermissionsRepository interface {
	ListOpenThreadPermissions(ctx context.Context, threadID, ownerUserID int64, now time.Time) ([]ThreadPermissionRow, error)
	ListOpenThreadSessionIDs(ctx context.Context, threadID int64) (map[int64]struct{}, error)
}

type UIReconnectStreamsRepository interface {
	OwnedActiveMachineExists(ctx context.Context, machineID, ownerUserID int64) (bool, error)
	CreateReconnectStream(ctx context.Context, params CreateReconnectStreamParams) error
	GetReconnectStream(ctx context.Context, streamID string, ownerUserID int64) (ReconnectStreamView, error)
}

type UISessionCompactRepository interface {
	GetSessionForCompact(ctx context.Context, sessionID int64) (CompactSessionRow, error)
	FindOpenCompactAction(ctx context.Context, sessionID int64) (*CompactActionRow, error)
	CreateCompactAction(ctx context.Context, params CreateCompactActionParams) (int64, error)
}
