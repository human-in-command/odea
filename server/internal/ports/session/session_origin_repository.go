package session

import (
	"context"

	"odea/server/internal/domain"
)

type SessionOriginRepository interface {
	ListSessionLaunchOrigins(ctx context.Context, sessionIDs []int64, readerSessionID int64) (map[int64]domain.SessionOriginReading, error)
}
