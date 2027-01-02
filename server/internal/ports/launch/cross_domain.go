package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type MachineLookup interface {
	GetMachineByOwnerAndName(ctx context.Context, ownerUserID int64, name string) (domain.Machine, error)
}

type SessionStore interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
	FindResumableSession(ctx context.Context, agentID int64, sessionKey string) (domain.SessionDetail, error)
	CloseSession(ctx context.Context, sessionID int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error)
	ReplaceHibernatedEndReason(ctx context.Context, sessionID int64, reason domain.SessionEndReason) error
}

type SessionMetadataStore interface {
	PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error)
	UpdateSessionReasoning(ctx context.Context, sessionID int64, reasoning string, now time.Time) error
	SetSessionTaskContract(ctx context.Context, sessionID int64, contractJSON []byte) error
	SetSessionPromptCacheTTL(ctx context.Context, sessionID int64, ttl string) error
	SetSessionToolVersionMajor(ctx context.Context, sessionID int64, installationID *int64, major string) error
}
