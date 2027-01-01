package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type PlanThreadEntryRepository interface {
	FindPlanThreadEntry(ctx context.Context, threadID, sessionID int64) (domain.PlanThreadEntry, bool, error)
	FindAgentReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error)
}
