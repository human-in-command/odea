package launch

import (
	"context"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

func (s *Service) checkLaunchedSeat(ctx context.Context, actor domain.Actor, asked string) error {
	launch, seated := s.seatLaunchOf(actor, asked)
	if !seated || launch.Seat == "" {
		return nil
	}
	return domain.ReadFailed(domain.SeatLaunchRefusal(launch.Seat, s.stores.Seats.CheckLaunchedSeat(ctx, launch)))
}

func (s *Service) reserveLaunchedSeatInTx(txCtx context.Context, input launchCreationInput, actionID int64) (*domain.LaunchedSeat, error) {
	if input.reinforcement != nil {
		if s.stores.Seats == nil {
			return nil, nil
		}
		launch := domain.SeatLaunch{
			ActionID:      actionID,
			OwnerUserID:   input.ownerUserID,
			CrewID:        input.in.CrewID,
			Seat:          domain.SeatKey(strings.TrimSpace(input.in.Seat)),
			Reinforcement: input.reinforcement,
		}
		return s.stores.Seats.ReserveLaunchedSeat(txCtx, launch, input.now)
	}
	launch, seated := s.seatLaunchOf(input.actor, input.in.Seat)
	if input.in.CrewID > 0 {
		launch, seated = ownerSeatLaunch(input.actor, input.in), s.stores.Seats != nil
	}
	if !seated {
		return nil, nil
	}
	launch.ActionID = actionID
	launched, err := s.stores.Seats.ReserveLaunchedSeat(txCtx, launch, input.now)
	return launched, seatRefusalOf(launch, err)
}

func (s *Service) seatLaunchOf(actor domain.Actor, asked string) (domain.SeatLaunch, bool) {
	if s.stores.Seats == nil || actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return domain.SeatLaunch{}, false
	}
	return domain.SeatLaunch{LauncherSessionID: actor.SessionID, Seat: domain.SeatKey(strings.TrimSpace(asked))}, true
}

func (s *Service) unclaimedSeatOwnerInTx(txCtx context.Context, actType, targetState string, actionID int64) (int64, error) {
	if s.stores.SeatReleases == nil || !toolaccounts.IsSpawnActionType(actType) {
		return 0, nil
	}
	switch targetState {
	case domain.ActionStateFailed, domain.ActionStateRejected, domain.ActionStateCancelled:
		return s.stores.SeatReleases.UnclaimedSeatOwner(txCtx, actionID)
	default:
		return 0, nil
	}
}

func (s *Service) publishStructuresChanged(ctx context.Context, ownerUserID int64) {
	if ownerUserID > 0 {
		shared.PublishUserEvent(ctx, s.bus, s.clock, ownerUserID, domain.LiveStructuresChanged{})
	}
}
