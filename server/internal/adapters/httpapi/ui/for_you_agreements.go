package ui

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) forYouAgreements(ctx context.Context, actor domain.Actor) []apiv3.Agreement {
	if h.deps.ListWaitingAgreements == nil || actor.Kind != domain.ActorOperator {
		return []apiv3.Agreement{}
	}
	waiting, err := h.deps.ListWaitingAgreements(ctx, actor)
	if err != nil && h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, "agreement cards could not be read", "error", err)
	}
	return domain.ShownAgreements(waiting)
}
