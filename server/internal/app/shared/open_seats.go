package shared

import (
	"context"

	"odea/server/internal/domain"
)

type OpenSeatReader interface {
	ReadOpenSeatsOf(ctx context.Context, ownerUserID, readerSessionID int64) ([]domain.OpenSeatEntry, error)
}

func ReadOpenSeats(ctx context.Context, seats OpenSeatReader, actor domain.Actor) ([]domain.OpenSeatEntry, error) {
	if seats == nil || actor.UserID <= 0 || actor.Kind == domain.ActorGateway {
		return nil, nil
	}
	return seats.ReadOpenSeatsOf(ctx, actor.UserID, actor.SessionID)
}
