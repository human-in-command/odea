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
// decision entries of the register. Both lists are most recent first and hold
// at most limit decisions.
type DecisionSource interface {
	// ThreadDecisions returns the latest decisions of one thread.
	ThreadDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
	// ProjectDecisions returns the latest decisions of the thread's project
	// taken in other threads.
	ProjectDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error)
}
