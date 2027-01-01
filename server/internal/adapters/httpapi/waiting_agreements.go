package httpapi

import (
	"context"

	"odea/server/internal/domain"
)

func (rt *Router) waitingAgreements(ctx context.Context, actor domain.Actor) ([]domain.WaitingAgreement, error) {
	if rt.deps.Agreements == nil {
		return nil, nil
	}
	return rt.deps.Agreements.WaitingAgreements(ctx, actor)
}
