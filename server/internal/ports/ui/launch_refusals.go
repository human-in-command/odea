package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type LaunchRefusalRepository interface {
	MarkLaunchRefusalSeen(ctx context.Context, ownerUserID, refusalID int64, seenAt time.Time) (domain.LaunchRefusal, error)
}
