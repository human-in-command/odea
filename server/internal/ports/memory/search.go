package memory

import (
	"context"

	"odea/server/internal/domain"
)

// It narrows the search: the access to each thread found is still checked one by one.
type ThreadScope interface {
	ListedThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error)
	OwnerThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error)
}

type SearchScope struct {
	ThreadIDs []int64
	// Both are 0 for a human, who reads threads whole.
	AgentID   int64
	SessionID int64
	// keeps only what ProjectSessionIDs wrote.
	ByProject         bool
	ProjectSessionIDs []int64
}

// It reads, and never writes.
type SearchStore interface {
	// Results are in cursor order, strictly before query's cursor.
	FindMatches(ctx context.Context, scope SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error)
	// Only threads open to all that the session is not in.
	CountJoinable(ctx context.Context, scope SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryJoinable, error)
	ThreadSubjects(ctx context.Context, threadIDs []int64) (map[int64]string, error)
	ProjectSessionIDs(ctx context.Context, userID int64, project string) ([]int64, error)
}
