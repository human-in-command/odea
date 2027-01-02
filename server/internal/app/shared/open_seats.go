package shared

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type OpenSeatReader interface {
	ReadOpenSeatsOf(ctx context.Context, ownerUserID, readerSessionID int64) ([]domain.OpenSeatEntry, error)
}

func ReadOpenSeats(ctx context.Context, seats OpenSeatReader, actor domain.Actor, unread *UnreadParts) []domain.OpenSeatEntry {
	if seats == nil || actor.UserID <= 0 || actor.Kind == domain.ActorGateway {
		return nil
	}
	entries, err := seats.ReadOpenSeatsOf(ctx, actor.UserID, actor.SessionID)
	unread.Read(ctx, apiv3.UnreadPartOpenSeats, err)
	return entries
}
