package launch

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (s *Service) checkLaunchedSeat(ctx context.Context, actor domain.Actor, asked string, level domain.CognitiveLevel) error {
	launch, seated := s.seatLaunchOf(actor, asked, level)
	if !seated || launch.Seat == "" {
		return nil
	}
	return domain.ReadFailed(domain.SeatLaunchRefusal(launch.Seat, s.stores.Seats.CheckLaunchedSeat(ctx, launch)))
}

func (s *Service) reserveLaunchedSeatInTx(txCtx context.Context, input launchCreationInput, actionID int64) (*domain.SeatHold, error) {
	launch, seated := s.seatLaunchOf(input.actor, input.in.Seat, input.level)
	if !seated {
		return nil, nil
	}
	launch.ActionID = actionID
	hold, err := s.stores.Seats.ReserveLaunchedSeat(txCtx, launch, input.now)
	return hold, domain.SeatLaunchRefusal(launch.Seat, err)
}

func (s *Service) seatLaunchOf(actor domain.Actor, asked string, level domain.CognitiveLevel) (domain.SeatLaunch, bool) {
	if s.stores.Seats == nil || actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return domain.SeatLaunch{}, false
	}
	return domain.SeatLaunch{LauncherSessionID: actor.SessionID, Seat: domain.SeatKey(strings.TrimSpace(asked)), Level: level}, true
}
