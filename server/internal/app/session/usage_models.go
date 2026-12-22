package session

import (
	"context"
	"fmt"

	sessionports "odea/server/internal/ports/session"
)

// GetUsageLaunchChains loads the handoff chains of the owner's sessions. A
// failed read returns an error: unknown must not look like "no handoff".
func (s *Service) GetUsageLaunchChains(ctx context.Context, ownerUserID int64, sessionIDs []int64) (sessionports.LaunchChains, error) {
	chains, err := s.stores.LaunchUsage.ListOwnerLaunchChains(ctx, ownerUserID, sessionIDs)
	if err != nil {
		return sessionports.LaunchChains{}, fmt.Errorf("load usage launch chains: %w", err)
	}
	return chains, nil
}
