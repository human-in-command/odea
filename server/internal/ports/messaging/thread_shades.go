package messaging

import "context"

type ThreadShadeRepository interface {
	ListThreadShades(ctx context.Context, userID, threadID int64, sessionIDs []int64) (map[string]int, error)
}
