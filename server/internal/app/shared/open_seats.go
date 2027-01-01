package shared

import (
	"context"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

func ReadOpenSeats(ctx context.Context, seats structuresports.OpenSeatReader, actor domain.Actor) ([]domain.OpenSeatEntry, error) {
	if seats == nil || actor.UserID <= 0 || actor.Kind == domain.ActorGateway {
		return nil, nil
	}
	return seats.ReadOpenSeatsOf(ctx, actor.UserID, actor.SessionID)
}
