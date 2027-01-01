package structures

import (
	"context"

	"odea/server/internal/domain"
)

type RelayRepository interface {
	ChooseLeastLoaded(ctx context.Context, lineages []int64) (int64, error)
	ReadRelayActor(ctx context.Context, sessionID int64) (domain.Actor, bool, error)
}
