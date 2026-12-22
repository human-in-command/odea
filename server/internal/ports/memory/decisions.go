package memory

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DecisionRecord is one stored decision with the facts that decide who sees
// it. Exactly one of Card and Register is set.
type DecisionRecord struct {
	Card     *domain.MemoryCard
	Register *domain.MemoryRegisterEntry
	// RegisterMessageID is the message a register entry cites, 0 if none.
	RegisterMessageID int64
	ThreadScope       string
	ThreadOwnerUserID int64
	// Project says where the posting session works; PosterUserID is that
	// session's user, 0 when no session posted the decision.
	Project      domain.SessionProjectInput
	PosterUserID int64
}

// DecisionKey is the position of a record in the order records are read.
type DecisionKey struct {
	At     time.Time
	ID     int64
	Source domain.MemoryDecisionSource
}

// DecisionFilter narrows stored decisions to candidates. It never decides
// visibility: the source checks every record it returns.
type DecisionFilter struct {
	ViewerUserID    int64
	ViewerAgentID   int64
	ThreadID        int64 // 0: every thread
	ExcludeThreadID int64 // 0: none
	Terms           []domain.MemorySearchTerm
	Before          *domain.MemoryCursor
	After           *DecisionKey // continue after this record
	Limit           int
}

// DecisionRecords reads stored decisions, most recent first to the
// millisecond, then by id and source, descending.
type DecisionRecords interface {
	ListDecisionRecords(ctx context.Context, filter DecisionFilter) ([]DecisionRecord, error)
	// SessionProject says where a session works; domain.ErrNotFound if the
	// session is unknown.
	SessionProject(ctx context.Context, sessionID int64) (domain.SessionProjectInput, error)
	// Projects returns the index of one user's projects.
	Projects(ctx context.Context, userID int64) (*domain.ProjectIndex, error)
}
