package structures

import (
	"context"

	"odea/server/internal/domain"
)

type OpenSeatReader interface {
	ReadOpenSeatsOf(ctx context.Context, ownerUserID, readerSessionID int64) ([]domain.OpenSeatEntry, error)
}
