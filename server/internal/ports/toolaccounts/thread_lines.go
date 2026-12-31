package toolaccounts

import (
	"context"
	"time"
)

type ThreadLines interface {
	PostThreadSystemMessage(ctx context.Context, threadID int64, content, event string, eventData []byte, now time.Time) (int64, error)
}
