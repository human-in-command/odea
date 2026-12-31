package messaging

import "context"

type OpenActivitySessionRow struct {
	ID         int64
	AgentID    int64
	Code       string
	Role       string
	AgentName  string
	Repo       string
	RelaunchOf *int64
}

type SpawnActionEdgeRow struct {
	RequesterSessionID *int64
	TargetSessionID    *int64
	ResultSessionID    *int64
	OriginThreadID     *int64
}

type RelevantThreadNodeRow struct {
	ThreadID  int64
	RefersTo  *int64
	AgentID   *int64
	SessionID *int64
	AgentType *string
}

type ThreadActivityRepository interface {
	LoadThreadActivity(ctx context.Context, viewerUserID int64, threadIDs []int64) (ThreadActivity, error)
	FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
}
