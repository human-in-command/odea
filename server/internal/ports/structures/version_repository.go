package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type VersionRepository interface {
	AddStructureVersion(ctx context.Context, ownerUserID int64, version domain.StructureVersion) (int, error)
	GetStructureVersion(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureVersion, error)
	ListStructureHistory(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureHistoryEntry, error)
	ValidateStructureVersion(ctx context.Context, ownerUserID, structureID int64, number int, now time.Time) error
}
