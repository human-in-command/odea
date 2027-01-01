package structures

import (
	"context"

	"odea/server/internal/domain"
)

type ChangeRepository interface {
	RecordStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord) error
	ListStructureChanges(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureChangeRecord, error)
}
