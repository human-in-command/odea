package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MachineLookup resolves owned machines for session launch and runtime account discovery.
type MachineLookup interface {
	GetMachineByOwnerAndName(ctx context.Context, ownerUserID int64, name string) (domain.Machine, error)
	ListMachines(ctx context.Context, ownerUserID int64, includeRetired bool) ([]domain.Machine, error)
}

// SessionStore is the narrow session read and termination contract owned by
// the orchestration service.
type SessionStore interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
	// FindResumableSession returns the last closed session of the agent for
	// sessionKey that a new session may continue, or domain.ErrNotFound.
	FindResumableSession(ctx context.Context, agentID int64, sessionKey string) (domain.SessionDetail, error)
	CloseSession(ctx context.Context, sessionID int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error)
	ReplaceHibernatedEndReason(ctx context.Context, sessionID int64, reason domain.SessionEndReason) error
}

// SessionMetadataStore persists session role, reasoning, and task contract
// updates owned by the orchestration service.
type SessionMetadataStore interface {
	PatchSession(ctx context.Context, sessionID int64, role *string, clearRole bool, now time.Time) (domain.SessionDetail, error)
	UpdateSessionReasoning(ctx context.Context, sessionID int64, reasoning string, now time.Time) error
	SetSessionTaskContract(ctx context.Context, sessionID int64, contractJSON []byte) error
	SetSessionPromptCacheTTL(ctx context.Context, sessionID int64, ttl string) error
}
