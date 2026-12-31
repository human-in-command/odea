package memory

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadAccess interface {
	ThreadReadAccess(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error)
}

// Every list is most recent first and holds only decisions the actor may see:
// the source applies visibility and the read point, its consumers never filter again.
type DecisionSource interface {
	ThreadDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
	// A caller without a project has none.
	ProjectDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
	// A caller that needs to know whether a page follows asks for one more.
	SearchDecisions(ctx context.Context, actor domain.Actor, query domain.MemorySearchQuery) ([]domain.MemoryDecision, error)
}
