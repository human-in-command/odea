package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type StructureRepository interface {
	CreateStructure(ctx context.Context, structure domain.StructureRecord, first domain.StructureVersion) (int64, error)
	LockStructure(ctx context.Context, ownerUserID, structureID int64) error
	GetStructure(ctx context.Context, ownerUserID, structureID int64) (domain.StructureRecord, error)
	ListStructures(ctx context.Context, ownerUserID int64) ([]domain.StructureRecord, error)
	SaveStructureLayout(ctx context.Context, ownerUserID, structureID int64, layout domain.StructureLayout) error
	SetStructureArchived(ctx context.Context, ownerUserID, structureID int64, archivedAt *time.Time) error
}
