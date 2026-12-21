package ports

import (
	"context"
	"time"
)

// PermissionWaitCard is an open permission wait card with the identity of its
// session, for the owner-facing views.
type PermissionWaitCard struct {
	ID          int64
	SessionID   int64
	Key         string // start of the blockage (RFC 3339 UTC)
	Tool        string
	Description string
	Seen        bool
	RequestedAt time.Time
	Handle      string
	AgentType   string
	Repo        string
	Machine     string
	SessionCode string
	SessionRole string
}

// SweptPermissionRequest is a permission request the sweeper has just closed.
type SweptPermissionRequest struct {
	ID        int64
	RequestID string
	MachineID int64
	SessionID int64
	State     string
}

// WorkerPermissionSweeper closes permission wait cards and permission requests
// that can no longer be answered. It is optional on WorkerRepository.
type WorkerPermissionSweeper interface {
	ClosePermissionWaitsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error)
	SweepPermissionRequests(ctx context.Context, now time.Time) ([]SweptPermissionRequest, error)
}

// WorkerCompactionSweeper cancels open manual compaction actions whose target
// session has ended.
type WorkerCompactionSweeper interface {
	CancelCompactionsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error)
}
