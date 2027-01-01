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
	Crews          []domain.CrewAtWork
	HiddenCrews    int
	Attention      []domain.Attention
}

func (s *Service) view(ctx context.Context, editor domain.StructureEditor, structureID int64, number int) (StructureView, error) {
	record, err := s.structures.GetStructure(ctx, editor.OwnerUserID, structureID)
	if err != nil {
		return StructureView{}, err
	}
	if number == 0 {
		number = record.LastVersion
	}
	version, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, structureID, number)
	if err != nil {
		return StructureView{}, err
	}
	shown := StructureView{Record: record, Version: version}
	if version.State() == domain.StructureVersionDraft {
		shown.Missing = domain.ValidateStructure(version.Snapshot().Structure)
	}
	if shown.Crews, shown.HiddenCrews, err = s.seenCrews(ctx, editor, structureID); err != nil {
		return StructureView{}, err
	}
	if shown.Attention, err = s.attention(ctx, editor, shown.Crews); err != nil {
		return StructureView{}, err
	}
	documents := slices.Collect(maps.Values(version.Documents))
	for index := range shown.Crews {
		if shown.Crews[index].Documents, err = s.crewDocuments.ListCrewDocuments(ctx, shown.Crews[index].ID); err != nil {
			return StructureView{}, err
		}
		documents = slices.AppendSeq(documents, maps.Values(shown.Crews[index].Documents))
	}
	shown.DocumentTitles, err = s.documents.ReadableDocumentTitles(ctx, editor.OwnerUserID, documents)
	return shown, err
}

func (s *Service) seenCrews(ctx context.Context, editor domain.StructureEditor, structureID int64) ([]domain.CrewAtWork, int, error) {
	every, err := s.crews.ListStructureCrews(ctx, editor.OwnerUserID, structureID)
	if err != nil || len(every) == 0 {
		return every, 0, err
	}
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return nil, 0, err
	}
	seen := make([]domain.CrewAtWork, 0, len(every))
	for _, crew := range every {
		if caller.Sees(crew) {
			seen = append(seen, crew)
		}
	}
	return seen, len(every) - len(seen), nil
}
