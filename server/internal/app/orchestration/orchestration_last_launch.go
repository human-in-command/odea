package orchestration

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// lastLaunchByProvider reads the date of the last launch on each provider, for
// free subscriptions without a reading to take turns (#970). A repository
// without the read keeps the order the turns would give with no launches
// recorded; a failed read is an error, the pick would depend on it.
func (s *Service) lastLaunchByProvider(ctx context.Context, ownerUserID int64) (map[string]time.Time, error) {
	if s.stores.Quotas == nil {
		return nil, nil
	}
	launches, err := s.stores.Quotas.ListProviderLastLaunches(ctx, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list last launches of owner %d: %w", ownerUserID, err)
	}
	return domain.LastLaunchByProvider(launches), nil
}
