package structures

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

type agreementFollower interface {
	FollowAgreements(ctx context.Context, work domain.CrewWork) (int, error)
}

type SeatFollower struct {
	waits          structuresports.SeatWaitRepository
	works          structuresports.CrewWorkRepository
	agreements     agreementFollower
	bus            ports.EventBus
	clock          ports.Clock
	wakes          structuresports.SeatWakeRepository
	waker          structuresports.SleeperWaker
	reinforcements structuresports.SeatReinforcementRepository
	idle           structuresports.ReinforcementIdleRepository
	relays         structuresports.RelayRepository
	launcher       structuresports.SeatReinforcementLauncher
	stopper        structuresports.SessionStopper
	txMgr          ports.TxManager
	pauses         structuresports.CrewPauseRepository
	levels         structuresports.OwnerAvailableLevelsReader
	location       *time.Location
}

func NewSeatFollower(waits structuresports.SeatWaitRepository, works structuresports.CrewWorkRepository, agreements agreementFollower, bus ports.EventBus, clock ports.Clock) *SeatFollower {
	return &SeatFollower{waits: waits, works: works, agreements: agreements, bus: bus, clock: clock}
}

func (follower *SeatFollower) SetSleeperWaker(wakes structuresports.SeatWakeRepository, waker structuresports.SleeperWaker) {
	follower.wakes, follower.waker = wakes, waker
}

func (follower *SeatFollower) SetCrewPause(txMgr ports.TxManager, pauses structuresports.CrewPauseRepository, levels structuresports.OwnerAvailableLevelsReader, location *time.Location) {
	follower.txMgr, follower.pauses, follower.levels, follower.location = txMgr, pauses, levels, location
}

func (follower *SeatFollower) FollowSeatWaits(ctx context.Context) (int, error) {
	crews, err := follower.waits.ListFollowedCrews(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	followed := 0
	levelsByOwner := map[int64]map[domain.CognitiveLevel]bool{}
	levelReadErrByOwner := map[int64]error{}
	for _, crew := range crews {
		count, err := follower.followCrew(ctx, crew, levelsByOwner, levelReadErrByOwner)
		if err != nil {
			failures = append(failures, fmt.Errorf("follow what waits in crew %d: %w", crew.ID, err))
		}
		followed += count
	}
	return followed, errors.Join(append(failures, follower.wakeHolders(ctx))...)
}

func (follower *SeatFollower) wakeHolders(ctx context.Context) error {
	if follower.wakes == nil {
		return nil
	}
	wakes, err := follower.wakes.ClaimSeatWakes(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, wake := range wakes {
		if wake.OwnerUserID != 0 {
			follower.publishOwnerRequest(ctx, wake.OwnerUserID, wake.ThreadID, wake.MessageID)
			continue
		}
		if follower.waker == nil {
			continue
		}
		if _, err := follower.waker.WakeHibernatedLineOfSession(ctx, wake.ThreadID, wake.SessionID); err != nil {
			failures = append(failures, fmt.Errorf("wake session %d for its request in thread %d: %w", wake.SessionID, wake.ThreadID, err))
		}
	}
	return errors.Join(failures...)
}

func (follower *SeatFollower) followCrew(ctx context.Context, crew domain.FollowedCrew, levelsByOwner map[int64]map[domain.CognitiveLevel]bool, levelReadErr map[int64]error) (int, error) {
	if crew.IsRemoved {
		return follower.followRequests(ctx, crew.RemovedWork())
	}
	work, isWorking, err := follower.works.ReadCrewWork(ctx, crew.ID, domain.AskedGesture{})
	if err != nil || !isWorking {
		return 0, err
	}
	pauseChanges, nextAbsences, pauseErr := follower.reconcileCrewPause(ctx, work, levelsByOwner, levelReadErr)
	if pauseErr == nil {
		work.Situation.Absences = nextAbsences
	}
	requests, requestErr := follower.followRequests(ctx, work)
	var agreements int
	var agreementErr error
	if follower.agreements != nil {
		agreements, agreementErr = follower.agreements.FollowAgreements(ctx, work)
	}
	if agreements > 0 || pauseChanges > 0 {
		shared.PublishUserEvent(ctx, follower.bus, follower.clock, work.Situation.Owner, domain.LiveStructuresChanged{})
	}
	reinforced, reinforceErr := follower.followReinforcements(ctx, work)
	stopped, idleErr := follower.followReinforcementIdle(ctx, work)
	return requests + agreements + pauseChanges + reinforced + stopped, errors.Join(pauseErr, requestErr, agreementErr, reinforceErr, idleErr)
}

func (follower *SeatFollower) ownerLevels(ctx context.Context, ownerID int64, levelsByOwner map[int64]map[domain.CognitiveLevel]bool, levelReadErr map[int64]error) (map[domain.CognitiveLevel]bool, bool, error) {
	if available, seen := levelsByOwner[ownerID]; seen {
		return available, true, nil
	}
	if _, failed := levelReadErr[ownerID]; failed {
		return nil, false, nil
	}
	available, err := follower.levels.AvailableCognitiveLevels(ctx, ownerID)
	if err != nil {
		levelReadErr[ownerID] = err
		return nil, false, err
	}
	levelsByOwner[ownerID] = available
	return available, true, nil
}

func (follower *SeatFollower) reconcileCrewPause(ctx context.Context, work domain.CrewWork, levelsByOwner map[int64]map[domain.CognitiveLevel]bool, levelReadErr map[int64]error) (int, []domain.CrewAbsence, error) {
	if follower.pauses == nil || follower.levels == nil || work.Mode != domain.CrewBlocks {
		return 0, work.Situation.Absences, nil
	}
	ownerID := work.Situation.Owner
	available, isRead, err := follower.ownerLevels(ctx, ownerID, levelsByOwner, levelReadErr)
	if err != nil || !isRead {
		return 0, work.Situation.Absences, err
	}
	now := follower.clock.Now().UTC()
	diff := domain.EvaluateCrewLevelAbsences(work.Situation.Plan, work.Situation.Sessions, available, work.Situation.Absences, now)
	if diff.IsEmpty() {
		return 0, work.Situation.Absences, nil
	}
	var alertThreadID int64
	var alertedSeats []domain.SeatKey
	var missed []domain.MissedWakeupNotice
	var didResumeAuto bool
	run := func(txCtx context.Context) error {
		needAlert, resumedAuto, err := follower.pauses.ApplyCrewAbsenceDiff(txCtx, work.CrewID, diff)
		if err != nil {
			return err
		}
		if len(needAlert) > 0 {
			if alertThreadID, err = follower.pauses.PostCrewPauseAlert(txCtx, ownerID, work.CrewID, needAlert, now); err != nil {
				return err
			}
			if alertThreadID != 0 {
				alertedSeats = needAlert
			}
		}
		if resumedAuto {
			didResumeAuto = true
			missed, err = follower.pauses.ResumeCrewOverdueWakeups(txCtx, work.CrewID, now, follower.location)
			return err
		}
		return nil
	}
	if follower.txMgr != nil {
		err = follower.txMgr.WithinTx(ctx, run)
	} else {
		err = run(ctx)
	}
	if err != nil {
		return 0, work.Situation.Absences, err
	}
	var alertedAt *time.Time
	if alertThreadID != 0 {
		alertedAt = &now
		liveMsg := domain.LiveMessageCreated{ThreadID: alertThreadID}
		shared.PublishUserEvent(ctx, follower.bus, follower.clock, ownerID, liveMsg)
		shared.PublishThreadEvent(ctx, follower.bus, follower.clock, alertThreadID, liveMsg)
	}
	publishMissedWakeups(ctx, follower.bus, follower.clock, ownerID, missed)
	if didResumeAuto {
		follower.tellAutoResumedCrew(ctx, ownerID, work, now)
	}
	nextAbsences := domain.ApplyCrewPauseDiff(work.Situation.Absences, diff, alertedSeats, alertedAt)
	changes := len(diff.Upsert) + len(diff.Remove) + len(diff.RemoveIfUnlifted)
	if changes == 0 && alertThreadID != 0 {
		changes = 1
	}
	return changes, nextAbsences, nil
}

func (follower *SeatFollower) tellAutoResumedCrew(ctx context.Context, ownerID int64, work domain.CrewWork, now time.Time) {
	store, ok := follower.pauses.(interface {
		sessionWakeTeller
		GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error)
	})
	if !ok {
		return
	}
	crew, err := store.GetCrew(ctx, ownerID, work.CrewID)
	if err != nil {
		slog.WarnContext(ctx, "auto-resume crew lookup failed", slog.Int64("crew_id", work.CrewID), slog.Any("error", err))
		return
	}
	if err := tellResumedCrewSessions(ctx, store, work.CrewID, crew.Name, work.Situation.Plan, 0, now); err != nil {
		slog.WarnContext(ctx, "auto-resume crew wakeup signal failed", slog.Int64("crew_id", work.CrewID), slog.Any("error", err))
	}
}

func (follower *SeatFollower) followRequests(ctx context.Context, work domain.CrewWork) (int, error) {
	now := follower.clock.Now().UTC()
	awaited, err := follower.waits.ListAwaitedRequests(ctx, work.CrewID)
	if err != nil {
		return 0, err
	}
	followed := 0
	var failures []error
	open := domain.OpenRequestsByLineage(awaited)
	for _, request := range awaited {
		var isDone bool
		var err error
		switch follow := work.FollowRequest(request, open, now); follow.Step {
		case domain.SeatWaitNothing:
		case domain.SeatWaitRemind:
			isDone, err = follower.waits.RemindRequest(ctx, work.CrewID, request, now)
		case domain.SeatWaitForget:
			err = follower.waits.ForgetRequests(ctx, work.CrewID, []int64{request.StatusID})
			isDone = err == nil
		case domain.SeatWaitMoveUp:
			isDone, err = follower.moveUp(ctx, domain.RequestMove{Work: work, Request: request, Open: open, Cause: follow.Cause}, now)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("follow request %d: %w", request.Request.MessageID, err))
		}
		if isDone {
			followed++
		}
	}
	return followed, errors.Join(failures...)
}

func (follower *SeatFollower) moveUp(ctx context.Context, move domain.RequestMove, now time.Time) (bool, error) {
	moved, hasMoved, err := follower.waits.MoveRequest(ctx, move, now)
	if err != nil || !hasMoved {
		return false, err
	}
	if moved.IsHanded && moved.Receiver.Party == domain.PlanPartyOwner {
		follower.publishOwnerRequest(ctx, move.Work.Situation.Owner, moved.Request.ThreadID, moved.Request.MessageID)
		return true, nil
	}
	shared.PublishUserEvent(ctx, follower.bus, follower.clock, move.Work.Situation.Owner, domain.LiveMessageCreated{ThreadID: moved.Request.ThreadID})
	return true, nil
}

func (follower *SeatFollower) publishOwnerRequest(ctx context.Context, ownerUserID, threadID, messageID int64) {
	shared.PublishUserEvent(ctx, follower.bus, follower.clock, ownerUserID, domain.LiveMessageCreated{ThreadID: threadID})
	shared.PublishUserEvent(ctx, follower.bus, follower.clock, ownerUserID, domain.LiveRequestCreated{
		ThreadID: threadID, MessageID: messageID, Kind: domain.MessageKindRequest,
	})
}
