package structures

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (s *Service) PauseCrew(ctx context.Context, actor domain.Actor, crewID int64) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if s.pauses == nil {
		return StructureView{}, domain.Unavailable(errors.New("crew pause is not configured"))
	}
	var structureID int64
	now := s.clock.Now().UTC()
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, caller, plan, err := s.lockCrewToPause(txCtx, editor, crewID)
		if err != nil {
			return err
		}
		if refusal := domain.CheckCrewPauseAuthority(caller, plan, crew.Crew, false, false); refusal != nil {
			return refusal
		}
		structureID = crew.StructureID
		if crew.PausedAt != nil {
			if !caller.IsOwner || crew.PausedBySeat == "" {
				return nil
			}
			return s.pauses.SetCrewManualPause(txCtx, crewID, crew.PausedAt, "")
		}
		return s.pauses.SetCrewManualPause(txCtx, crewID, &now, caller.Seat)
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) ResumeCrew(ctx context.Context, actor domain.Actor, crewID int64, liftAbsence bool) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if s.pauses == nil {
		return StructureView{}, domain.Unavailable(errors.New("crew pause is not configured"))
	}
	var structureID int64
	var missed []domain.MissedWakeupNotice
	var resumed bool
	var crewName string
	var resumedPlan domain.StructurePlan
	now := s.clock.Now().UTC()
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, caller, plan, err := s.lockCrewToPause(txCtx, editor, crewID)
		if err != nil {
			return err
		}
		hasUnlifted := len(crew.PausingSeats()) > 0
		wasPaused := crew.IsPaused()
		wasPausedForWakeups := crew.Mode == domain.CrewBlocks && wasPaused
		wantsLift := liftAbsence
		if !caller.IsOwner && crew.PausedAt == nil && hasUnlifted {
			wantsLift = true
		}
		if refusal := domain.CheckCrewPauseAuthority(caller, plan, crew.Crew, true, wantsLift); refusal != nil {
			return refusal
		}
		structureID = crew.StructureID
		if crew.PausedAt != nil {
			if err := s.pauses.SetCrewManualPause(txCtx, crewID, nil, ""); err != nil {
				return err
			}
		}
		if liftAbsence && hasUnlifted {
			if _, err := s.pauses.LiftCrewAbsences(txCtx, crewID, now); err != nil {
				return err
			}
			hasUnlifted = false
		}
		stillPaused := hasUnlifted
		if wasPaused && !stillPaused {
			resumed = true
			crewName = crew.Name
			resumedPlan = plan
		}
		if wasPausedForWakeups && !stillPaused {
			missed, err = s.pauses.ResumeCrewOverdueWakeups(txCtx, crewID, now, s.location)
			return err
		}
		return nil
	}); err != nil {
		return StructureView{}, err
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, missed)
	if resumed {
		excludeSessionID := int64(0)
		if actor.Kind == domain.ActorSession {
			excludeSessionID = actor.SessionID
		}
		s.tellResumedCrew(ctx, crewID, crewName, resumedPlan, excludeSessionID, now)
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) lockCrewToPause(ctx context.Context, editor domain.StructureEditor, crewID int64) (domain.CrewAtWork, domain.StructureCaller, domain.StructurePlan, error) {
	crew, err := s.lockCrew(ctx, editor.OwnerUserID, crewID, 0)
	if err != nil {
		return domain.CrewAtWork{}, domain.StructureCaller{}, domain.StructurePlan{}, err
	}
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return domain.CrewAtWork{}, domain.StructureCaller{}, domain.StructurePlan{}, err
	}
	if !caller.Sees(crew) {
		return domain.CrewAtWork{}, domain.StructureCaller{}, domain.StructurePlan{}, domain.ErrNotFound
	}
	version, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, crew.StructureID, crew.Version)
	return crew, caller, version.Plan, err
}

func (s *Service) PauseCrewForAgent(ctx context.Context, actor domain.Actor, crewID int64) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(domain.StructureEditor) (StructureView, error) {
		return s.PauseCrew(ctx, actor, crewID)
	})
}

func (s *Service) ResumeCrewForAgent(ctx context.Context, actor domain.Actor, crewID int64, liftAbsence bool) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(domain.StructureEditor) (StructureView, error) {
		return s.ResumeCrew(ctx, actor, crewID, liftAbsence)
	})
}

func publishMissedWakeups(ctx context.Context, bus ports.EventBus, clock ports.Clock, ownerUserID int64, notices []domain.MissedWakeupNotice) {
	for _, notice := range notices {
		msgEv := domain.LiveMessageCreated{ThreadID: notice.ThreadID}
		stopEv := domain.LiveWakeupStopped{
			ThreadID: notice.ThreadID,
			WakeupID: notice.WakeupID,
			Number:   notice.Number,
			Reason:   domain.WakeupEndReasonMissedDuringPause,
		}
		shared.PublishUserEvent(ctx, bus, clock, ownerUserID, msgEv)
		shared.PublishThreadEvent(ctx, bus, clock, notice.ThreadID, msgEv)
		shared.PublishUserEvent(ctx, bus, clock, ownerUserID, stopEv)
		shared.PublishThreadEvent(ctx, bus, clock, notice.ThreadID, stopEv)
	}
}

type sessionWakeTeller interface {
	ListSeatSessions(ctx context.Context, crewID int64) (map[domain.SeatKey][]int64, error)
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}

func (s *Service) tellResumedCrew(ctx context.Context, crewID int64, crewName string, plan domain.StructurePlan, excludeSessionID int64, now time.Time) {
	if s.seats == nil {
		return
	}
	tellResumedCrewSessions(ctx, s.seats, crewID, crewName, plan, excludeSessionID, now)
}

func tellResumedCrewSessions(ctx context.Context, teller sessionWakeTeller, crewID int64, crewName string, plan domain.StructurePlan, excludeSessionID int64, now time.Time) {
	seatSessions, err := teller.ListSeatSessions(ctx, crewID)
	if err != nil {
		return
	}
	targets := domain.CrewResumeWakeupTargets(plan, seatSessions, excludeSessionID)
	if len(targets) == 0 {
		return
	}
	line := domain.CrewResumeWakeupLine(crewName)
	for _, sessionID := range targets {
		_ = teller.TellSession(ctx, sessionID, line, now)
	}
}
