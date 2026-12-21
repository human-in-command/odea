package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// BreadcrumbRepository persists targeted agent breadcrumbs and resolves
// agent routing metadata for deck mutations.
type BreadcrumbRepository interface {
	ListAgentThreadSessions(ctx context.Context, threadID, agentID int64) ([]*int64, error)
	DoneSessionChain(ctx context.Context, sessionID int64) ([]domain.SessionChainLink, error)
	InsertDeckBreadcrumb(ctx context.Context, toAgent int64, toSession *int64, threadID int64, fromAgent int64, line string, now time.Time) (int64, error)
	GetAgentName(ctx context.Context, agentID int64) (string, error)
	GetAgentMachineID(ctx context.Context, agentID int64) (int64, error)
}
