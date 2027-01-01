package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UISilentCandidateRow struct {
	ThreadID      int64
	Subject       string
	SessionID     int64
	Code          string
	Handle        string
	Role          *string
	StartedAt     time.Time
	JoinedAt      *time.Time
	LastMessageAt *time.Time
	LastHumanAt   *time.Time
	WaitingHuman  bool
}

type UIRecentMessageRow struct {
	ID         int64
	ThreadID   int64
	Kind       domain.MessageKind
	AgentID    int64
	AuthorName string
	Author     string
	AgentType  string
	External   bool
	Code       string
	CreatedAt  time.Time
	SessionID  int64
}

type UIRecentDeliveryRow struct {
	SessionCode string
	ThreadID    int64
	Upto        int64
	At          time.Time
	SessionID   int64
}

type UIRecentRepository interface {
	ListSilentSessionCandidates(ctx context.Context, userID int64) ([]UISilentCandidateRow, error)
	GetLastVisibleMessageID(ctx context.Context, userID int64) (int64, error)
	ListRecentMessages(ctx context.Context, userID int64, since *time.Time, afterID *int64) ([]UIRecentMessageRow, error)
	ListRecentDeliveries(ctx context.Context, userID int64, since time.Time) ([]UIRecentDeliveryRow, error)
}

type UIPresenceActivityRepository interface {
	ListOpenNonHumanSessionIDs(ctx context.Context, userID int64) ([]int64, error)
	ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error)
	ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error)
}
