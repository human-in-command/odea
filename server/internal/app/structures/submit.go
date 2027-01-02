package structures

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) newChange(editor domain.StructureEditor, gesture domain.CrewChangeGesture, target domain.StructureVersion, base int, reason string) domain.StructureChangeRecord {
	return domain.StructureChangeRecord{
		StructureID: target.StructureID, Version: target.Number, BaseVersion: base, Gesture: gesture, State: domain.StructureChangeApplied,
		AuthorSessionID: editor.SessionID, Reason: reason, CreatedAt: s.clock.Now(),
	}
}

func (s *Service) submit(ctx context.Context, editor domain.StructureEditor, caller domain.StructureCaller, answer domain.StructureAnswer,
	change crewChange, isNow bool,
) (*domain.StructureChangeRecord, error) {
	if refusal := caller.CheckApplyNow(isNow); refusal != nil {
		return nil, refusal
	}
	switch answer.Verdict {
	case domain.StructureVerdictYes:
		return nil, s.apply(ctx, editor, &change, isNow)
	case domain.StructureVerdictAgreement:
		return s.ask(ctx, editor, caller, change)
	}
	return nil, answer.ChangeRefusal()
}

func (s *Service) checkAskedChanges(ctx context.Context, ownerUserID int64, change crewChange, lastValidated int) error {
	var before domain.StructureSnapshot
	if change.record.BaseVersion > 0 {
		base, err := s.versions.GetStructureVersion(ctx, ownerUserID, change.record.StructureID, change.record.BaseVersion)
		if err != nil {
			return err
		}
		before = base.Snapshot()
	}
	comparison := domain.CompareStructures(before, change.target.Snapshot())
	if refusal := domain.CheckStructureRequestChanges(change.record, lastValidated, comparison); refusal != nil {
		return refusal
	}
	return nil
}

func (s *Service) ask(ctx context.Context, editor domain.StructureEditor, caller domain.StructureCaller, change crewChange) (*domain.StructureChangeRecord, error) {
	asked := change.record
	if refusal := domain.CheckStructureRequestReason(asked.Reason); refusal != nil {
		return nil, refusal
	}
	asked.State, asked.Crews = domain.StructureChangePending, change.touched()
	pending, err := s.changes.ListPendingStructureChanges(ctx, editor.OwnerUserID, change.structureIDs(), change.crewIDs())
	if err != nil {
		return nil, err
	}
	replaced, refusal := caller.ReplacesRequests(asked, pending)
	if refusal != nil {
		return nil, refusal
	}
	for _, changeID := range replaced {
		if err := s.changes.CloseStructureChange(ctx, editor.OwnerUserID, domain.StructureChangeRecord{ID: changeID, State: domain.StructureChangeOutdated}, s.clock.Now()); err != nil {
			return nil, err
		}
	}
	if asked.ID, err = s.changes.RecordStructureChange(ctx, editor.OwnerUserID, asked); err != nil {
		return nil, err
	}
	var seen []domain.CrewAtWork
	for _, move := range change.moves {
		if caller.Sees(move.Crew) {
			seen = append(seen, move.Crew)
		}
	}
	shown := asked.SeenWith(seen)
	return &shown, nil
}

func (s *Service) apply(ctx context.Context, editor domain.StructureEditor, change *crewChange, isNow bool) error {
	record := &change.record
	record.Crews = change.touched()
	switch record.Gesture {
	case domain.CrewChangeArchive:
		if err := s.archive(ctx, editor.OwnerUserID, *record); err != nil {
			return err
		}
	case domain.CrewChangeInstall:
		crew, err := s.installCrew(ctx, editor.OwnerUserID, *change)
		if err != nil {
			return err
		}
		record.Crews = []domain.StructureChangeCrew{{CrewID: crew.ID, CrewName: crew.Name, Mode: crew.Mode}}
	case domain.CrewChangeValidate:
		if err := s.versions.ValidateStructureVersion(ctx, editor.OwnerUserID, record.StructureID, record.Version, s.clock.Now()); err != nil {
			return err
		}
	}
	waits, err := s.waitsOf(ctx, editor.OwnerUserID, *change, isNow)
	if err != nil {
		return err
	}
	for index := range record.Crews {
		record.Crews[index].State = domain.CrewChangeApplied
		if _, waiting := waits[record.Crews[index].CrewID]; waiting {
			record.Crews[index].State = domain.CrewChangeWaiting
		}
	}
	if record.ID != 0 {
		err = s.changes.CloseStructureChange(ctx, editor.OwnerUserID, *record, s.clock.Now())
	} else {
		record.ID, err = s.changes.RecordStructureChange(ctx, editor.OwnerUserID, *record)
	}
	if err != nil {
		return err
	}
	for _, move := range change.moves {
		if wait, waiting := waits[move.Crew.ID]; waiting {
			err = s.askSeats(ctx, record.ID, wait)
		} else {
			var movedMissed []domain.MissedWakeupNotice
			var movedResumed *resumedCrewNotice
			movedMissed, movedResumed, err = s.move(ctx, editor.OwnerUserID, record.Gesture, move, change.target)
			change.missed = append(change.missed, movedMissed...)
			if movedResumed != nil {
				change.resumed = append(change.resumed, *movedResumed)
			}
		}
		if err != nil {
			return err
		}
	}
	if err := s.closeOutdated(ctx, editor.OwnerUserID, *change); err != nil {
		return err
	}
	if change.onMissed != nil && len(change.missed) > 0 {
		change.onMissed(change.missed)
	}
	if change.onResumed != nil && len(change.resumed) > 0 {
		change.onResumed(change.resumed)
	}
	return nil
}

func (s *Service) installCrew(ctx context.Context, ownerUserID int64, change crewChange) (domain.Crew, error) {
	record := change.record
	crew := domain.Crew{
		StructureID: record.StructureID, Version: record.Version, RepositoryID: record.Setup.RepositoryID,
		Name: record.Setup.Name, Mode: record.Setup.Mode, CreatedAt: s.clock.Now(),
	}
	var err error
	if crew.ID, err = s.crews.CreateCrew(ctx, ownerUserID, crew); err != nil {
		return crew, err
	}
	if err := s.crewDocuments.SaveCrewDocuments(ctx, crew.ID, change.documents); err != nil {
		return crew, err
	}
	if err := s.settleStandingThreads(ctx, ownerUserID, crew, domain.StructurePlan{}, change.target); err != nil {
		return crew, err
	}
	if change.onInstall != nil {
		change.onInstall(crew)
	}
	return crew, nil
}

func (s *Service) closeOutdated(ctx context.Context, ownerUserID int64, applied crewChange) error {
	pending, err := s.changes.ListPendingStructureChanges(ctx, ownerUserID, applied.structureIDs(), applied.crewIDs())
	if err != nil {
		return err
	}
	for _, request := range pending {
		target, stands, err := s.stillStands(ctx, ownerUserID, request)
		if err != nil {
			return err
		}
		if stands {
			continue
		}
		request.State = domain.StructureChangeOutdated
		if err := s.close(ctx, ownerUserID, target, request); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) close(ctx context.Context, ownerUserID int64, target domain.StructureRecord, request domain.StructureChangeRecord) error {
	if err := s.changes.CloseStructureChange(ctx, ownerUserID, request, s.clock.Now()); err != nil {
		return err
	}
	return s.tellAuthor(ctx, target, request)
}

func (s *Service) tellAuthor(ctx context.Context, target domain.StructureRecord, request domain.StructureChangeRecord) error {
	if request.AuthorSessionID == nil {
		return nil
	}
	return s.seats.TellSession(ctx, *request.AuthorSessionID, request.LineToAuthor(target.Name, target.ArchivedAt != nil), s.clock.Now())
}

func (s *Service) stillStands(ctx context.Context, ownerUserID int64, request domain.StructureChangeRecord) (domain.StructureRecord, bool, error) {
	target, err := s.structures.GetStructure(ctx, ownerUserID, request.StructureID)
	if err != nil {
		return target, false, err
	}
	crews := map[int64]domain.Crew{}
	for _, touched := range request.Crews {
		crew, err := s.crews.GetCrew(ctx, ownerUserID, touched.CrewID)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return target, false, err
		}
		crews[crew.ID] = crew
	}
	return target, request.StillStands(target, crews), nil
}
