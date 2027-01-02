package handoff

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// HandoffInventoryRepository loads session thread inventories, live spawned
// sessions, and launch metadata for successor instruction enrichment.
type HandoffInventoryRepository interface {
	BuildSessionThreadInventory(ctx context.Context, sessionID, agentID int64, now time.Time) ([]domain.HandoffThreadInventory, error)
	ListAliveSpawnedSessions(ctx context.Context, sessionID int64) ([]domain.HandoffLaunchedSession, int, error)
	GetSessionLastSpawnAction(ctx context.Context, sessionID int64) (*domain.Action, error)
	GetSessionHandoffMetadata(ctx context.Context, sessionID int64) (model, reasoning string, installationID *int64, err error)
}

// HandoffLifecycleRepository manages handoff cancellation
// and end-state transitions.
type HandoffLifecycleRepository interface {
	AbandonHandoff(ctx context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error)
	SilentlyCancelPendingHandoffNotes(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (int64, error)
	SetHandoffEnd(ctx context.Context, handoffID int64, endMode string, endActionID *int64) error
	SetHandoffPendingEnd(ctx context.Context, handoffID int64, since time.Time) error
	GetBlockingHandoffStateBySession(ctx context.Context, sessionID int64) (domain.HandoffState, error)
}

// HandoffReturnRepository handles pending-end completion and return / silent
// successor queries for the AFTER_RETURN guard.
type HandoffReturnRepository interface {
	TakePendingHandoffEnd(ctx context.Context, handoffID int64) (bool, error)
	GetPendingEndHandoffsBySessions(ctx context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error)
	GetHandoffReturnTimestamp(ctx context.Context, handoffID int64) (*time.Time, error)
	// ListHandoffReturnTimestamps is GetHandoffReturnTimestamp for several
	// handoffs in one query; a handoff without return has no entry.
	ListHandoffReturnTimestamps(ctx context.Context, handoffIDs []int64) (map[int64]time.Time, error)
	GetSuccessorRecentReturn(ctx context.Context, sessionID int64) (domain.SuccessorRecentReturn, error)
	ListSilentDoneHandoffsByOwner(ctx context.Context, ownerUserID int64, cutoff time.Time) ([]domain.Handoff, error)
}

// HandoffCoreRepository persists core session handoff records and seen marks.
type HandoffCoreRepository interface {
	CreateHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error)
	GetHandoffByID(ctx context.Context, id int64) (domain.Handoff, error)
	GetHandoffByActionID(ctx context.Context, actionID int64) (domain.Handoff, error)
	GetActiveHandoffBySession(ctx context.Context, sessionID int64) (domain.Handoff, error)
	ListHandoffsByOwner(ctx context.Context, ownerUserID int64, includeSeen bool, limit int) ([]domain.Handoff, error)
	MarkHandoffSeen(ctx context.Context, handoffID int64, ownerUserID int64, seenAt time.Time) (domain.Handoff, error)
}

// HandoffRelayRepository handles handoff note deposits, attachment relays,
// auto-handoff guards, and session breadcrumbs.
type HandoffRelayRepository interface {
	UpdateHandoffNoteAndLaunch(ctx context.Context, handoffID int64, note string, actionID int64, depositedAt time.Time) (domain.Handoff, error)
	ReadSuccession(ctx context.Context, predecessorSessionID, successorSessionID int64) (domain.Succession, error)
	CompleteHandoffAttachment(ctx context.Context, handoffID, predecessorSessionID, successorAgentID, successorSessionID int64, relayContent string, relayEventData []byte, now time.Time) (bool, []domain.HandoffTransferredThread, error)
	SetAbandonedHandoffSuccessor(ctx context.Context, handoffID, successorSessionID int64) error
	GetSessionAutoHandoffGuard(ctx context.Context, sessionID int64) (domain.AutoHandoffGuard, error)
	InsertSessionBreadcrumb(ctx context.Context, toAgent int64, toSession *int64, kind, line string, now time.Time) (int64, error)
}

// AutoHandoffQueueRepository persists the per-owner FIFO queue of sessions
// waiting on their owner's automatic handoff pace across server restarts (#2344).
type AutoHandoffQueueRepository interface {
	KeepHandoffNote(ctx context.Context, handoffID int64, note string, depositedAt time.Time) (domain.Handoff, error)
	EnqueueAutoHandoff(ctx context.Context, sessionID, ownerUserID int64, queuedAt time.Time) (bool, error)
	DequeueAutoHandoffsBatch(ctx context.Context, sessionIDs []int64) error
	ListAutoHandoffQueue(ctx context.Context) ([]domain.AutoHandoffQueueEntry, error)
	ListAutoHandoffQueueByOwner(ctx context.Context, ownerUserID int64) ([]domain.AutoHandoffQueueEntry, error)
	GetOwnerLastAutoHandoffAt(ctx context.Context, ownerUserID int64) (*time.Time, error)
}

// AutoHandoffNoticeRepository persists active pre-compaction in-turn notices (#2412).
type AutoHandoffNoticeRepository interface {
	ClaimAutoHandoffNotice(ctx context.Context, notice domain.AutoHandoffNotice) (bool, error)
	GetAutoHandoffNotice(ctx context.Context, sessionID int64) (domain.AutoHandoffNotice, error)
	ConsumeAutoHandoffNotice(ctx context.Context, sessionID int64) (bool, error)
	ClearAutoHandoffNotice(ctx context.Context, sessionID int64) error
	ClearAutoHandoffNoticesBatch(ctx context.Context, sessionIDs []int64) error
}
