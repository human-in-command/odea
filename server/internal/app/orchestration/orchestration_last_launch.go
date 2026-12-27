package orchestration

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// lastLaunchByProvider reads the date of the last launch per subscription and
// quota, breaking ties between equal offers (#2740). A failed read is an error.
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
