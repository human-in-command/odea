package structures

import (
	"context"
	"errors"
	"log/slog"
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
	now := s.clock.Now().UTC()
	outcome, err := s.resumeCrewInTx(ctx, editor, crewID, liftAbsence, now)
	if err != nil {
		return StructureView{}, err
	}
	publishMissedWakeups(ctx, s.bus, s.clock, editor.OwnerUserID, outcome.missed)
	if outcome.resumed {
		excludeSessionID := int64(0)
		if actor.Kind == domain.ActorSession {
			excludeSessionID = actor.SessionID
		}
		s.tellResumedCrew(ctx, crewID, outcome.crewName, outcome.plan, excludeSessionID, now)
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: outcome.structureID}, nil)
}

type resumeCrewOutcome struct {
	structureID int64
	missed      []domain.MissedWakeupNotice
	resumed     bool
	crewName    string
	plan        domain.StructurePlan
}

func (s *Service) resumeCrewInTx(ctx context.Context, editor domain.StructureEditor, crewID int64, liftAbsence bool, now time.Time) (resumeCrewOutcome, error) {
	var out resumeCrewOutcome
	err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, caller, plan, err := s.lockCrewToPause(txCtx, editor, crewID)
		if err != nil {
			return err
		}
		hasUnlifted := len(crew.PausingSeats()) > 0
		wasPaused := crew.IsPaused()
		wasPausedForWakeups := crew.Mode == domain.CrewBlocks && wasPaused
		wantsLift := liftAbsence || (!caller.IsOwner && crew.PausedAt == nil && hasUnlifted)
		if refusal := domain.CheckCrewPauseAuthority(caller, plan, crew.Crew, true, wantsLift); refusal != nil {
			return refusal
		}
		out.structureID = crew.StructureID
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
			out.resumed, out.crewName, out.plan = true, crew.Name, plan
		}
		if wasPausedForWakeups && !stillPaused {
			out.missed, err = s.pauses.ResumeCrewOverdueWakeups(txCtx, crewID, now, s.location)
			return err
		}
		return nil
	})
	return out, err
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

type resumedCrewNotice struct {
	crewID   int64
	crewName string
	plan     domain.StructurePlan
}

type sessionWakeTeller interface {
	ListSeatSessions(ctx context.Context, crewID int64) (map[domain.SeatKey][]int64, error)
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}

func (s *Service) tellResumedCrews(ctx context.Context, notices []resumedCrewNotice, now time.Time) {
	for _, notice := range notices {
		s.tellResumedCrew(ctx, notice.crewID, notice.crewName, notice.plan, 0, now)
	}
}

func (s *Service) tellResumedCrew(ctx context.Context, crewID int64, crewName string, plan domain.StructurePlan, excludeSessionID int64, now time.Time) {
	if s.seats == nil {
		return
	}
	if err := tellResumedCrewSessions(ctx, s.seats, crewID, crewName, plan, excludeSessionID, now); err != nil {
		slog.WarnContext(ctx, "resume crew wakeup signal failed", slog.Int64("crew_id", crewID), slog.Any("error", err))
	}
}

func tellResumedCrewSessions(ctx context.Context, teller sessionWakeTeller, crewID int64, crewName string, plan domain.StructurePlan, excludeSessionID int64, now time.Time) error {
	seatSessions, err := teller.ListSeatSessions(ctx, crewID)
	if err != nil {
		return err
	}
	targets := domain.CrewResumeWakeupTargets(plan, seatSessions, excludeSessionID)
	if len(targets) == 0 {
		return nil
	}
	line := domain.CrewResumeWakeupLine(crewName)
	var failures []error
	for _, sessionID := range targets {
		if err := teller.TellSession(ctx, sessionID, line, now); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
