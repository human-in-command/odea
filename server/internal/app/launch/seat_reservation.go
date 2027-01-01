package launch

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (s *Service) reserveLaunchedSeatInTx(txCtx context.Context, input launchCreationInput, actionID int64) (*domain.SeatHold, error) {
	if s.stores.Seats == nil || input.actor.Kind != domain.ActorSession || input.actor.SessionID <= 0 {
		return nil, nil
	}
	return s.stores.Seats.ReserveLaunchedSeat(txCtx, domain.SeatLaunch{
		ActionID:          actionID,
		LauncherSessionID: input.actor.SessionID,
		Seat:              domain.SeatKey(strings.TrimSpace(input.in.Seat)),
		Level:             input.level,
	}, input.now)
}
