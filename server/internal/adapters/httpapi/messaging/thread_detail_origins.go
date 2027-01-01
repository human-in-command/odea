package messaging

import (
	"context"

	"odea/server/internal/domain"
)

func (h *Handler) setStructureOrigins(ctx context.Context, actor domain.Actor, detail *threadDetailResponse) error {
	origins, err := h.deps.Messaging.ListStructureOrigins(ctx, actor, detail.ID)
	if err != nil {
		return err
	}
	detail.StructureOrigin = origins.Thread.Shown()
	detail.StructureAgreements = domain.ShownOriginAgreements(origins.Agreements[0])
	for _, wakeups := range [][]threadWakeupResponse{detail.Wakeups, detail.EndedWakeups} {
		for index := range wakeups {
			wakeups[index].StructureOrigin = origins.Wakeups[wakeups[index].Number].Shown()
			wakeups[index].StructureAgreements = domain.ShownOriginAgreements(origins.Agreements[wakeups[index].Number])
		}
	}
	return nil
}
