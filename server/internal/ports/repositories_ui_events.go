package ports

import "context"

// UIThreadParticipantEventTarget identifies a machine or user channel to notify on thread UI events.
type UIThreadParticipantEventTarget struct {
	MachineID *int64
	UserID    *int64
}

// UIEventsRepository resolves routing targets for thread and session-lineage UI events.
type UIEventsRepository interface {
	GetThreadEventTargets(ctx context.Context, threadID int64) (ownerUserID *int64, teamID *int64, err error)
	ListThreadParticipantEventTargets(ctx context.Context, threadID int64) ([]UIThreadParticipantEventTarget, error)
	ListSessionAncestorTeamIDs(ctx context.Context, sessionIDs []int64) ([]int64, error)
}
