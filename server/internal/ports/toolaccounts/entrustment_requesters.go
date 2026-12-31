package toolaccounts

import (
	"context"
	"time"
)

type EntrustmentRequesters interface {
	SessionInThread(ctx context.Context, ownerUserID, threadID, sessionID int64) (bool, error)
	NotifyEntrustmentRequester(ctx context.Context, sessionID int64, line string, now time.Time) error
}
