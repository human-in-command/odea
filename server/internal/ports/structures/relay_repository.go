package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type RelayRepository interface {
	ChooseLeastLoaded(ctx context.Context, lineages []int64) (int64, error)
	ReadRelayActor(ctx context.Context, sessionID int64) (domain.Actor, bool, error)
	ReadSessionRolesByAddress(ctx context.Context, ownerUserID int64, addresses []string) (map[string]string, error)
	TellRelay(ctx context.Context, sessionID int64, line string, now time.Time) error
}
