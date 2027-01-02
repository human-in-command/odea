package structures

import (
	"context"
	"errors"
	"maps"
	"slices"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

type StructureView struct {
	Record         domain.StructureRecord
	Version        domain.StructureVersion
	DocumentTitles map[int64]string
	Missing        *domain.Refusal
	Crews          []domain.CrewAtWork
	Occupants      []domain.SeatOccupant
	HiddenCrews    int
	Request        *domain.StructureChangeRecord
	VersionRequest *domain.StructureChangeRecord
	Attention      []domain.Attention
	Installed      *domain.Crew
	Fill           *domain.CrewFillResult
}

func (s *Service) tellScreens(ctx context.Context, ownerUserID int64) {
	shared.PublishUserEvent(ctx, s.bus, s.clock, ownerUserID, domain.LiveStructuresChanged{})
}

func (s *Service) tellAndView(ctx context.Context, editor domain.StructureEditor, written domain.StructureVersion, request *domain.StructureChangeRecord) (StructureView, error) {
	s.tellScreens(ctx, editor.OwnerUserID)
	shown, err := s.viewWritten(ctx, editor, written)
	shown.Request = request
	return shown, err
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
		return shown, err
	}
	if err := s.populateEmptySeats(ctx, editor.OwnerUserID, version, shown.Crews); err != nil {
		return shown, err
	}
	if shown.Occupants, err = s.occupantsOf(ctx, editor, shown.Crews); err != nil {
		return shown, err
	}
	if shown.Attention, err = s.attentionOf(ctx, editor, structureID, shown.Crews); err != nil {
		return shown, err
	}
	documents, err := s.loadCrewDocuments(ctx, shown.Crews)
	if err != nil {
		return shown, err
	}
	for index := range shown.Crews {
		held, err := s.waitIn(ctx, editor.OwnerUserID, shown.Crews[index])
		if err != nil {
			return shown, err
		}
		if held != nil {
			shown.Crews[index].Waiting = &held.waiting
		}
	}
	documents = slices.AppendSeq(documents, maps.Values(version.Documents))
	shown.DocumentTitles, err = s.documents.ReadableDocumentTitles(ctx, editor.OwnerUserID, documents)
	if err != nil {
		return shown, err
	}
	shown.VersionRequest, err = s.versionRequest(ctx, editor, version, shown.Crews)
	return shown, err
}

func (s *Service) versionRequest(ctx context.Context, editor domain.StructureEditor, version domain.StructureVersion, seen []domain.CrewAtWork) (*domain.StructureChangeRecord, error) {
	last, err := s.changes.GetLastVersionChange(ctx, editor.OwnerUserID, version.StructureID, version.Number)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if last.IsApplied() {
		return nil, nil
	}
	if editor.SessionID != nil {
		last = last.SeenWith(seen)
	}
	return &last, nil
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

func (s *Service) populateEmptySeats(ctx context.Context, ownerUserID int64, shownVersion domain.StructureVersion, crews []domain.CrewAtWork) error {
	if len(crews) == 0 {
		return nil
	}
	plans := map[int]domain.StructurePlan{shownVersion.Number: shownVersion.Plan}
	for index := range crews {
		crewVersion := crews[index].Version
		if crewVersion == 0 {
			crewVersion = shownVersion.Number
		}
		plan, known := plans[crewVersion]
		if !known {
			followed, err := s.versions.GetStructureVersion(ctx, ownerUserID, crews[index].StructureID, crewVersion)
			if err != nil {
				return err
			}
			plan = followed.Plan
			plans[crewVersion] = plan
		}
		crews[index].EmptySeats = crews[index].CountEmptySeats(plan)
	}
	return nil
}
