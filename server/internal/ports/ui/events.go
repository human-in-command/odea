package ui

import "context"

type UIThreadParticipantEventTarget struct {
	MachineID *int64
	UserID    *int64
}

type UIEventsRepository interface {
	GetThreadEventTargets(ctx context.Context, threadID int64) (ownerUserID *int64, teamID *int64, err error)
	ListThreadParticipantEventTargets(ctx context.Context, threadID int64) ([]UIThreadParticipantEventTarget, error)
	ListSessionAncestorTeamIDs(ctx context.Context, sessionIDs []int64) ([]int64, error)
}
