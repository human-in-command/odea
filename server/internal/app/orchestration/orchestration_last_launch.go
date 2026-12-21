package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// lastLaunchByProvider reads the date of the last launch on each provider, for
// free subscriptions without a reading to take turns (#970). A repository
// without the read, or a failed one, keeps the order the turns would give with
// no launches recorded.
func (s *Service) lastLaunchByProvider(ctx context.Context, ownerUserID int64) map[string]time.Time {
	if s.stores.ToolAccounts == nil {
		return nil
	}
	launches, err := s.stores.ToolAccounts.ListProviderLastLaunches(ctx, ownerUserID)
	if err != nil {
		return nil
	}
	return domain.LastLaunchByProvider(launches)
}
