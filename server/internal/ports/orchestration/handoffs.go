package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// HandoffRepository provides handoff inventory enrichment, lifecycle
// transitions, predecessor termination tracking, and return status queries.
type HandoffRepository interface {
	// Inventory and instruction enrichment.
	BuildSessionThreadInventory(ctx context.Context, sessionID, agentID int64, now time.Time) ([]domain.HandoffThreadInventory, error)
	ListAliveSpawnedSessions(ctx context.Context, sessionID int64) ([]domain.HandoffLaunchedSession, error)
	GetSessionLastSpawnAction(ctx context.Context, sessionID int64) (*domain.Action, error)
	GetSessionHandoffMetadata(ctx context.Context, sessionID int64) (model, reasoning string, installationID *int64, err error)

	// Handoff lifecycle transitions and predecessor termination tracking.
	AbandonHandoff(ctx context.Context, handoffID int64, reason string, now time.Time) (bool, error)
	SilentlyCancelPendingHandoffNotes(ctx context.Context, sessionID int64, reason string, now time.Time) (int64, error)
	UpdateHandoffParameters(ctx context.Context, handoffID int64, paramsJSON []byte) error
	SetHandoffEnd(ctx context.Context, handoffID int64, endMode string, endActionID *int64) error
	SetHandoffPendingEnd(ctx context.Context, handoffID int64, since time.Time) error
	TakePendingHandoffEnd(ctx context.Context, handoffID int64) (bool, error)
	GetPendingEndHandoffBySession(ctx context.Context, sessionID int64) (domain.Handoff, error)

	// Return / silent successor tracking and AFTER_RETURN guard.
	GetHandoffReturnTimestamp(ctx context.Context, handoffID int64) (*time.Time, error)
	GetSuccessorRecentReturn(ctx context.Context, sessionID int64) (returnedAt *time.Time, doneAt *time.Time, err error)
	ListSilentDoneHandoffsByOwner(ctx context.Context, ownerUserID int64, cutoff time.Time) ([]domain.Handoff, error)
}

// HandoffCoreRepository persists core session handoff records, note deposits,
// attachment relays, auto-handoff guards, and session breadcrumbs.
type HandoffCoreRepository interface {
	CreateHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error)
	GetHandoffByID(ctx context.Context, id int64) (domain.Handoff, error)
	GetHandoffByActionID(ctx context.Context, actionID int64) (domain.Handoff, error)
	GetActiveHandoffBySession(ctx context.Context, sessionID int64) (domain.Handoff, error)
	ListHandoffsByOwner(ctx context.Context, ownerUserID int64, includeSeen bool, limit int) ([]domain.Handoff, error)
	MarkHandoffSeen(ctx context.Context, handoffID int64, ownerUserID int64, seenAt time.Time) (domain.Handoff, error)
	UpdateHandoffNoteAndLaunch(ctx context.Context, handoffID int64, note string, actionID int64, depositedAt time.Time) (domain.Handoff, error)
	CompleteHandoffAttachment(ctx context.Context, handoffID, predecessorSessionID, successorAgentID, successorSessionID int64, relayContent string, relayEventData []byte, now time.Time) (bool, []domain.HandoffTransferredThread, error)
	SetAbandonedHandoffSuccessor(ctx context.Context, handoffID, successorSessionID int64) error
	GetSessionAutoHandoffGuard(ctx context.Context, sessionID int64) (domain.AutoHandoffGuard, error)
	InsertSessionBreadcrumb(ctx context.Context, toAgent int64, toSession *int64, kind, line string, now time.Time) (int64, error)
}
