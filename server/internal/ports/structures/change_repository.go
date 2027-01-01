package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ChangeRepository interface {
	RecordStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord) (int64, error)
	CloseStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord, now time.Time) error
	GetStructureChange(ctx context.Context, ownerUserID, changeID int64) (domain.StructureChangeRecord, error)
	GetLastVersionChange(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureChangeRecord, error)
	ListStructureChanges(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureChangeRecord, error)
	ListPendingStructureChanges(ctx context.Context, ownerUserID int64, structureIDs, crewIDs []int64) ([]domain.StructureChangeRecord, error)
}
