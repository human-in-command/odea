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
	for _, wakeups := range [][]threadWakeupResponse{detail.Wakeups, detail.EndedWakeups} {
		for index := range wakeups {
			wakeups[index].StructureOrigin = origins.Wakeups[wakeups[index].Number].Shown()
		}
	}
	return nil
}
