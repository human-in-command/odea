package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CallerRepository interface {
	GetStructureCaller(ctx context.Context, ownerUserID, sessionID int64) (domain.StructureCaller, error)
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}
