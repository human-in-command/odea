package structures

import (
	"context"
	"log/slog"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) Accept(ctx context.Context, actor domain.Actor, requestID int64, decision Decision) (StructureView, error) {
	var isOutdated bool
	var shownID int64
	var missed []domain.MissedWakeupNotice
	var resumed []resumedCrewNotice
	var installed *domain.Crew
	err := s.answer(ctx, actor, requestID, domain.StructureChangeApplied, decision.Reason,
		func(txCtx context.Context, editor domain.StructureEditor, target domain.StructureRecord, request domain.StructureChangeRecord, stands bool) error {
			if !stands {
				isOutdated = true
				request.State, request.Answer = domain.StructureChangeOutdated, nil
				return s.close(txCtx, editor.OwnerUserID, target, request)
			}
			change, err := s.changeAsked(txCtx, editor.OwnerUserID, request)
			if err != nil {
				return err
			}
			change.onInstall = func(crew domain.Crew) { installed = &crew }
			if err := s.apply(txCtx, editor, &change, decision.IsAppliedNow); err != nil {
				return err
			}
			missed = append(missed, change.missed...)
			resumed = append(resumed, change.resumed...)
			shownID = change.record.ShownStructure()
			return s.tellAuthor(txCtx, target, change.record)
		})
	if err == nil && isOutdated {
		return StructureView{}, domain.OutdatedStructureRequest()
	}
	if err != nil {
		return StructureView{}, err
	}
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	var fill *domain.CrewFillResult
	if installed != nil && s.fillSources != nil && s.launcher != nil {
		var fillErr error
		if fill, fillErr = s.fillCrewSeats(ctx, editor.OwnerUserID, installed.ID); fillErr != nil {
			slog.WarnContext(ctx, "auto-fill after accepting crew install failed", slog.Int64("crew_id", installed.ID), slog.Any("error", fillErr))
		} else {
			s.tellScreens(ctx, editor.OwnerUserID)
		}
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
	s.tellResumedCrews(ctx, resumed, s.clock.Now().UTC())
	shown, err := s.viewWritten(ctx, editor, domain.StructureVersion{StructureID: shownID})
	shown.Installed = installed
	shown.Fill = fill
	return shown, err
}

func (s *Service) Refuse(ctx context.Context, actor domain.Actor, requestID int64, reason string) error {
	return s.answer(ctx, actor, requestID, domain.StructureChangeRefused, reason, s.closeUnapplied)
}

func (s *Service) Close(ctx context.Context, actor domain.Actor, requestID int64) error {
	return s.answer(ctx, actor, requestID, domain.StructureChangeClosed, "", s.closeUnapplied)
}

func (s *Service) closeUnapplied(ctx context.Context, editor domain.StructureEditor, target domain.StructureRecord, request domain.StructureChangeRecord, _ bool) error {
	return s.close(ctx, editor.OwnerUserID, target, request)
}

func (s *Service) answer(ctx context.Context, actor domain.Actor, requestID int64, state domain.StructureChangeState, reason string,
	settle func(context.Context, domain.StructureEditor, domain.StructureRecord, domain.StructureChangeRecord, bool) error,
) error {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return refusal
	}
	if refusal := domain.CheckStructureAnswerer(editor); refusal != nil {
		return refusal
	}
	if refusal := domain.CheckStructureAnswerReason(reason); refusal != nil {
		return refusal
	}
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		request, err := s.lockRequest(txCtx, editor.OwnerUserID, requestID)
		if err != nil {
			return err
		}
		if refusal := domain.CheckStructureRequestAnswer(request.State); refusal != nil {
			return refusal
		}
		target, stands, err := s.stillStands(txCtx, editor.OwnerUserID, request)
		if err != nil {
			return err
		}
		request.State, request.Answer = state, &domain.StructureChangeAnswer{Reason: reason, AnsweredAt: s.clock.Now()}
		return settle(txCtx, editor, target, request, stands)
	}); err != nil {
		return err
	}
	s.tellScreens(ctx, editor.OwnerUserID)
	return nil
}

func (s *Service) lockRequest(ctx context.Context, ownerUserID, requestID int64) (domain.StructureChangeRecord, error) {
	request, err := s.changes.GetStructureChange(ctx, ownerUserID, requestID)
	if err != nil {
		return request, err
	}
	structureIDs := []int64{request.StructureID}
	for _, touched := range request.Crews {
		structureIDs = append(structureIDs, touched.FormerStructureID)
	}
	slices.Sort(structureIDs)
	for _, structureID := range slices.Compact(structureIDs) {
		if err := s.structures.LockStructure(ctx, ownerUserID, structureID); err != nil {
			return request, err
		}
	}
	return s.changes.GetStructureChange(ctx, ownerUserID, requestID)
}

func (s *Service) changeAsked(ctx context.Context, ownerUserID int64, request domain.StructureChangeRecord) (crewChange, error) {
	change := crewChange{record: request}
	target, err := s.versions.GetStructureVersion(ctx, ownerUserID, request.StructureID, request.Version)
	if err != nil {
		return change, err
	}
	change.target = target
	switch request.Gesture {
	case domain.CrewChangeInstall:
		if request.Setup != nil && request.Setup.RepositoryID != nil {
			_, err = s.locks.LockRepositoryCrews(ctx, ownerUserID, *request.Setup.RepositoryID)
		}
	case domain.CrewChangeEditDraft, domain.CrewChangeValidate:
		crews, lockErr := s.locks.LockStructureCrews(ctx, ownerUserID, request.StructureID)
		if lockErr != nil {
			return change, lockErr
		}
		change.moves, err = s.movesTo(ctx, ownerUserID, crews, target)
	default:
		change.moves, err = s.movesOfOneCrew(ctx, ownerUserID, request, target, s.locks.LockCrew)
	}
	return change, err
}

func (s *Service) movesOfOneCrew(ctx context.Context, ownerUserID int64, request domain.StructureChangeRecord, target domain.StructureVersion,
	find func(context.Context, int64, int64) (domain.CrewAtWork, error),
) ([]domain.CrewMove, error) {
	var moves []domain.CrewMove
	for _, touched := range request.Crews {
		crew, err := find(ctx, ownerUserID, touched.CrewID)
		if err != nil {
			return nil, err
		}
		if request.Gesture == domain.CrewChangeRemove {
			moves = append(moves, domain.CrewMove{Crew: crew, Before: target.Snapshot(), IsRemoval: true})
			continue
		}
		before, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
		if err != nil {
			return nil, err
		}
		if request.Gesture == domain.CrewChangeSwitchMode {
			moves = append(moves, domain.CrewMove{Crew: crew, Before: before.Snapshot(), After: before.Snapshot(), Mode: touched.Mode})
			continue
		}
		moves = append(moves, domain.CrewMove{Crew: crew, Before: before.Snapshot(), After: target.Snapshot(), IsReplacement: crew.StructureID != target.StructureID})
	}
	return moves, nil
}
