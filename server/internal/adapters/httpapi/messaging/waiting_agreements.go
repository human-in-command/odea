package messaging

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) waitingAgreements(ctx context.Context, actor domain.Actor, afterID, beforeID int64) ([]apiv3.Agreement, error) {
	isFirstPage := afterID == 0 && beforeID == 0
	if actor.Kind != domain.ActorSession || !isFirstPage {
		return nil, nil
	}
	waiting, err := h.deps.ListWaitingAgreements(ctx, actor)
	if err != nil {
		return nil, err
	}
	return domain.ShownAgreements(waiting), nil
}
