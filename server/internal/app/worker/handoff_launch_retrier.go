package worker

import "context"

type HandoffLaunchRetrier interface {
	RetryRejectedHandoffLaunch(ctx context.Context, handoffID, rejectedActionID int64, reasonCode, reason string) (bool, error)
}
