package toolaccounts

import (
	"context"
	"time"
)

type SubscriptionRequesters interface {
	SessionInThread(ctx context.Context, ownerUserID, threadID, sessionID int64) (bool, error)
	NotifyRequester(ctx context.Context, sessionID int64, line string, now time.Time) error
}
