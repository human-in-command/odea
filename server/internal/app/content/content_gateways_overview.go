package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) ListManagedGateways(ctx context.Context, actor domain.Actor) ([]domain.ManagedGateway, time.Time, error) {
	now := s.clock.Now().UTC()
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return nil, now, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only a signed-in person can list guest accesses.",
			"Sign in to the web interface.",
		)
	}
	gateways, err := s.stores.GatewayRuntime.ListManagedGateways(ctx, actor.UserID)
	if err != nil {
		return nil, now, err
	}
	domain.SortManagedGateways(gateways, now)
	return gateways, now, nil
}
