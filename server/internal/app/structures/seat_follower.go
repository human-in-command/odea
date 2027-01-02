package structures

import (
	"context"
	"errors"
	"fmt"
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
}

func NewSeatFollower(waits structuresports.SeatWaitRepository, works structuresports.CrewWorkRepository, agreements agreementFollower, bus ports.EventBus, clock ports.Clock) *SeatFollower {
	return &SeatFollower{waits: waits, works: works, agreements: agreements, bus: bus, clock: clock}
}

func (follower *SeatFollower) SetSleeperWaker(wakes structuresports.SeatWakeRepository, waker structuresports.SleeperWaker) {
	follower.wakes, follower.waker = wakes, waker
}

func (follower *SeatFollower) FollowSeatWaits(ctx context.Context) (int, error) {
	crews, err := follower.waits.ListFollowedCrews(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	followed := 0
	for _, crew := range crews {
		count, err := follower.followCrew(ctx, crew)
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

func (follower *SeatFollower) followCrew(ctx context.Context, crew domain.FollowedCrew) (int, error) {
	if crew.IsRemoved {
		return follower.followRequests(ctx, crew.RemovedWork())
	}
	work, isWorking, err := follower.works.ReadCrewWork(ctx, crew.ID, domain.AskedGesture{})
	if err != nil || !isWorking {
		return 0, err
	}
	requests, requestErr := follower.followRequests(ctx, work)
	agreements, agreementErr := follower.agreements.FollowAgreements(ctx, work)
	if agreements > 0 {
		shared.PublishUserEvent(ctx, follower.bus, follower.clock, work.Situation.Owner, domain.LiveStructuresChanged{})
	}
	reinforced, reinforceErr := follower.followReinforcements(ctx, work)
	stopped, idleErr := follower.followReinforcementIdle(ctx, work)
	return requests + agreements + reinforced + stopped, errors.Join(requestErr, agreementErr, reinforceErr, idleErr)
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
