package memory

import (
	"context"

	"odea/server/internal/domain"
)

// ThreadAccess answers how far an actor may read a thread.
type ThreadAccess interface {
	ThreadReadAccess(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error)
}

// DecisionSource reads decisions where they were taken: answered cards and
// decision entries of the register. Every list is most recent first and holds
// only decisions the actor may see: the source applies visibility and the
// read point, its consumers never filter again.
type DecisionSource interface {
	// ThreadDecisions returns the latest decisions of one thread.
	ThreadDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
	// ProjectDecisions returns the latest decisions of the calling session's
	// project taken outside threadID; a caller without a project has none.
	ProjectDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
	// SearchDecisions returns at most query.Limit decisions matching the
	// query's terms, thread and project, strictly before its cursor. A caller
	// that needs to know whether a page follows asks for one more.
	SearchDecisions(ctx context.Context, actor domain.Actor, query domain.MemorySearchQuery) ([]domain.MemoryDecision, error)
}
