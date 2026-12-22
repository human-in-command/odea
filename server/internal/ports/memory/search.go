package memory

import (
	"context"

	"odea/server/internal/domain"
)

// ThreadScope lists the threads a search looks into. It narrows the search:
// the access to each thread found is still checked one by one.
type ThreadScope interface {
	// ListedThreadIDs returns the threads the thread list shows the actor.
	ListedThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error)
	// OwnerThreadIDs returns the threads the actor's owner sees, those the
	// actor is not in included.
	OwnerThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error)
}

// SearchScope is where a search looks.
type SearchScope struct {
	ThreadIDs []int64
	// AgentID and SessionID name the calling session, whose read points bound
	// the messages; both are 0 for a human, who reads threads whole.
	AgentID   int64
	SessionID int64
	// ByProject keeps only what ProjectSessionIDs wrote.
	ByProject         bool
	ProjectSessionIDs []int64
}

// SearchStore finds what a search looks for. It reads, and never writes.
type SearchStore interface {
	// FindMatches returns at most query.Limit threads, messages and documents
	// of scope that match query, strictly before its cursor, in cursor order.
	FindMatches(ctx context.Context, scope SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryMatch, error)
	// CountJoinable counts the matches of each thread of scope open to all
	// that the session is not in: at most query.Limit threads, the most
	// recently active first.
	CountJoinable(ctx context.Context, scope SearchScope, query domain.MemorySearchQuery) ([]domain.MemoryJoinable, error)
	// ThreadSubjects returns the subject of each thread.
	ThreadSubjects(ctx context.Context, threadIDs []int64) (map[int64]string, error)
	// ProjectSessionIDs returns the user's sessions that work in project.
	ProjectSessionIDs(ctx context.Context, userID int64, project string) ([]int64, error)
}
