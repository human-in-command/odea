package launch

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
)

func (s *Service) checkOwnerSeat(ctx context.Context, actor domain.Actor, asked LaunchSessionInput) error {
	if asked.CrewID <= 0 || s.stores.Seats == nil {
		return nil
	}
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return refusal
	}
	launch := ownerSeatLaunch(actor, asked)
	return domain.ReadFailed(seatRefusalOf(launch, s.stores.Seats.CheckLaunchedSeat(ctx, launch)))
}

func ownerSeatLaunch(actor domain.Actor, asked LaunchSessionInput) domain.SeatLaunch {
	return domain.SeatLaunch{OwnerUserID: actor.UserID, CrewID: asked.CrewID, Seat: domain.SeatKey(strings.TrimSpace(asked.Seat))}
}

func (s *Service) resolveOwnerSeatRole(ctx context.Context, actor domain.Actor, asked LaunchSessionInput) (LaunchSessionInput, error) {
	if strings.TrimSpace(asked.Role) != "" || asked.CrewID <= 0 || s.stores.OwnerSeats == nil {
		return asked, nil
	}
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return asked, refusal
	}
	launch := ownerSeatLaunch(actor, asked)
	seat, err := s.stores.OwnerSeats.ReadOwnerSeat(ctx, launch)
	if err != nil {
		return asked, domain.ReadFailed(seatRefusalOf(launch, err))
	}
	asked.Role = domain.CrewFillRole(seat)
	return asked, nil
}

func (s *Service) LaunchIntoSeat(ctx context.Context, actor domain.Actor, asked LaunchSessionInput, record RefusalRecorder) (LaunchSessionResult, error) {
	resolved, err := s.resolveOwnerSeatRole(ctx, actor, asked)
	if err != nil {
		record(ctx, actor, asked.Machine, asked.Tool, asked.CWD, err)
		return LaunchSessionResult{}, err
	}
	result, err := s.LaunchSession(ctx, actor, resolved)
	if err != nil {
		record(ctx, actor, resolved.Machine, resolved.Tool, resolved.CWD, err)
	}
	return result, err
}

type RefusalRecorder func(ctx context.Context, actor domain.Actor, machine, tool, cwd string, err error)

func seatRefusalOf(launch domain.SeatLaunch, err error) error {
	if launch.CrewID > 0 && errors.Is(err, domain.ErrSeatNotPlanned) {
		return domain.SeatNotOfCrew(launch.Seat)
	}
	return domain.SeatLaunchRefusal(launch.Seat, err)
}
