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
	waits      structuresports.SeatWaitRepository
	works      structuresports.CrewWorkRepository
	agreements agreementFollower
	bus        ports.EventBus
	clock      ports.Clock
}

func NewSeatFollower(waits structuresports.SeatWaitRepository, works structuresports.CrewWorkRepository, agreements agreementFollower, bus ports.EventBus, clock ports.Clock) *SeatFollower {
	return &SeatFollower{waits: waits, works: works, agreements: agreements, bus: bus, clock: clock}
}

func (follower *SeatFollower) FollowSeatWaits(ctx context.Context) (int, error) {
	crews, err := follower.waits.ListFollowedCrews(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	followed := 0
	for _, crewID := range crews {
		count, err := follower.followCrew(ctx, crewID)
		if err != nil {
			failures = append(failures, fmt.Errorf("follow what waits in crew %d: %w", crewID, err))
		}
		followed += count
	}
	return followed, errors.Join(failures...)
}

func (follower *SeatFollower) followCrew(ctx context.Context, crewID int64) (int, error) {
	work, isWorking, err := follower.works.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil || !isWorking {
		return 0, err
	}
	requests, requestErr := follower.followRequests(ctx, crewID, work)
	agreements, agreementErr := follower.agreements.FollowAgreements(ctx, work)
	if agreements > 0 {
		shared.PublishUserEvent(ctx, follower.bus, follower.clock, work.Situation.Owner, domain.LiveStructuresChanged{})
	}
	return requests + agreements, errors.Join(requestErr, agreementErr)
}

func (follower *SeatFollower) followRequests(ctx context.Context, crewID int64, work domain.CrewWork) (int, error) {
	now := follower.clock.Now().UTC()
	awaited, err := follower.waits.ListAwaitedRequests(ctx, crewID)
	if err != nil {
		return 0, err
	}
	followed := 0
	open := domain.OpenRequestsByLineage(awaited)
	for _, request := range awaited {
		isDone := false
		switch follow := work.FollowRequest(request, open, now); follow.Step {
		case domain.SeatWaitNothing:
		case domain.SeatWaitRemind:
			isDone, err = follower.waits.RemindRequest(ctx, crewID, request, now)
		case domain.SeatWaitForget:
			err = follower.waits.ForgetRequests(ctx, crewID, []int64{request.StatusID})
			isDone = err == nil
		case domain.SeatWaitMoveUp:
			isDone, err = follower.moveUp(ctx, domain.RequestMove{Work: work, Request: request, Open: open, Cause: follow.Cause}, now)
		}
		if err != nil {
			return followed, err
		}
		if isDone {
			followed++
		}
	}
	return followed, nil
}

func (follower *SeatFollower) moveUp(ctx context.Context, move domain.RequestMove, now time.Time) (bool, error) {
	moved, hasMoved, err := follower.waits.MoveRequest(ctx, move, now)
	if err == nil && moved.IsHanded && moved.Receiver.Party == domain.PlanPartyOwner {
		shared.PublishUserEvent(ctx, follower.bus, follower.clock, move.Work.Situation.Owner, domain.LiveRequestCreated{
			ThreadID: moved.Request.ThreadID, MessageID: moved.Request.MessageID, Kind: domain.MessageKindRequest,
		})
	}
	return hasMoved, err
}
