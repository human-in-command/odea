package messaging

import (
	"context"

	"odea/server/internal/domain"
)

func (h *Handler) setThreadStructure(ctx context.Context, actor domain.Actor, detail *threadDetailResponse) error {
	if err := h.setStructureOrigins(ctx, actor, detail); err != nil {
		return err
	}
	return h.setStructureSeats(ctx, actor, detail)
}

func (h *Handler) setStructureOrigins(ctx context.Context, actor domain.Actor, detail *threadDetailResponse) error {
	origins, err := h.deps.Messaging.ListStructureOrigins(ctx, actor, detail.ID)
	if err != nil {
		return err
	}
	detail.StructureOrigin, detail.StructureLink = origins.Thread.Shown(), origins.Link.Shown()
	detail.StructureAgreements = domain.ShownOriginAgreements(origins.Agreements[0])
	for _, wakeups := range [][]threadWakeupResponse{detail.Wakeups, detail.EndedWakeups} {
		for index := range wakeups {
			wakeups[index].StructureOrigin = origins.Wakeups[wakeups[index].Number].Shown()
			wakeups[index].StructureAgreements = domain.ShownOriginAgreements(origins.Agreements[wakeups[index].Number])
		}
	}
	return nil
}

func (h *Handler) setStructureSeats(ctx context.Context, actor domain.Actor, detail *threadDetailResponse) error {
	crew, err := h.deps.Messaging.GetThreadCrew(ctx, actor, detail.ID)
	if err != nil {
		return err
	}
	detail.Crew = crew.Shown()
	for index := range detail.Participants {
		detail.Participants[index].StructureSeat = crew.SeatShownFor(detail.Participants[index].SessionID)
	}
	return nil
}
