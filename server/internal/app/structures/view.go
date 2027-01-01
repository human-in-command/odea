package structures

import (
	"context"
	"maps"
	"slices"

	"odea/server/internal/domain"
)

type StructureView struct {
	Record         domain.StructureRecord
	Version        domain.StructureVersion
	DocumentTitles map[int64]string
	Missing        *domain.Refusal
}

func (s *Service) view(ctx context.Context, ownerUserID, structureID int64, number int) (StructureView, error) {
	record, err := s.structures.GetStructure(ctx, ownerUserID, structureID)
	if err != nil {
		return StructureView{}, err
	}
	if number == 0 {
		number = record.LastVersion
	}
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, structureID, number)
	if err != nil {
		return StructureView{}, err
	}
	titles, err := s.documents.ReadableDocumentTitles(ctx, ownerUserID, slices.Collect(maps.Values(version.Documents)))
	if err != nil {
		return StructureView{}, err
	}
	shown := StructureView{Record: record, Version: version, DocumentTitles: titles}
	if version.State() == domain.StructureVersionDraft {
		shown.Missing = domain.ValidateStructure(version.Snapshot().Structure)
	}
	return shown, nil
}
