package runtime

import (
	"context"

	"odea/server/internal/domain"
)

// The previously recorded context_used is what detects a compaction.
type ConnectorSessionGuard struct {
	SessionID      int64
	MachineID      int64
	Ended          bool
	ContextUsed    *int
	Model          string
	Reasoning      string
	ToolAccountID  *int64
	InstallationID *int64
	Adapter        string
	AgentType      string
	TokenBaseline  *domain.SessionTokenBaseline
}

// Batches must not contain duplicate sessions.
type ConnectorBatchRepository interface {
	// GetConnectorSessionGuards returns a guard per existing session ID;
	// unknown IDs are absent from the map.
	GetConnectorSessionGuards(ctx context.Context, sessionIDs []int64) (map[int64]ConnectorSessionGuard, error)
	GetConversationTokenBaselines(ctx context.Context, sessionIDs []int64) (map[int64]*domain.SessionTokenBaseline, error)
	UpsertSessionMetricsBatch(ctx context.Context, recs []domain.SessionMetricRecord) error
	UpsertActivityMinutesBatch(ctx context.Context, recs []domain.ActivityMinuteRecord) error
}
