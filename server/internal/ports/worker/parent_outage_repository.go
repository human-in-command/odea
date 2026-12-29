package worker

import "context"

type ParentOutageRepository interface {
	ResolveLiveParentSession(ctx context.Context, parentSessionID int64) (*ParentOutageTarget, error)
	ClaimParentOutageEpisode(ctx context.Context, childSessionID int64, episodeKey string) (bool, error)
	ClearRecoveredParentOutageEpisodes(ctx context.Context, ownerUserID int64, stillBlockedSessionIDs []int64) error
}
