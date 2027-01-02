package structures

import "context"

type SleeperWaker interface {
	WakeHibernatedLineOfSession(ctx context.Context, threadID, sessionID int64) (int, error)
}
