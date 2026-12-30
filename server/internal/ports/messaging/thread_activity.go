package messaging

import "context"

// OpenActivitySessionRow is an open non-human session loaded for activity propagation.
type OpenActivitySessionRow struct {
	ID         int64
	AgentID    int64
	Code       string
	Role       string
	AgentName  string
	Repo       string
	RelaunchOf *int64
}

// SpawnActionEdgeRow is a spawn/launch action linking requester/target/result sessions and origin thread.
type SpawnActionEdgeRow struct {
	RequesterSessionID *int64
	TargetSessionID    *int64
	ResultSessionID    *int64
	OriginThreadID     *int64
}

// RelevantThreadNodeRow is an open thread and optional participant row returned by relevant_threads traversal.
type RelevantThreadNodeRow struct {
	ThreadID  int64
	RefersTo  *int64
	AgentID   *int64
	SessionID *int64
	AgentType *string
}

// ThreadActivityRepository queries open sessions, spawn edges, and visible open threads
// for transitive working-state propagation.
type ThreadActivityRepository interface {
	LoadThreadActivity(ctx context.Context, viewerUserID int64, threadIDs []int64) (ThreadActivity, error)
	FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
}
