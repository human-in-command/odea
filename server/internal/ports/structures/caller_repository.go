package structures

import (
	"context"

	"odea/server/internal/domain"
)

type CallerRepository interface {
	GetStructureCaller(ctx context.Context, ownerUserID, sessionID int64) (domain.StructureCaller, error)
}
