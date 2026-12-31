package ui

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (h *Handler) OwnedMachineFromPath(r *http.Request, actor domain.Actor) (domain.Machine, error) {
	id, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		return domain.Machine{}, err
	}
	return h.ownedMachine(r.Context(), actor, id)
}

func (h *Handler) ownedMachine(ctx context.Context, actor domain.Actor, id int64) (domain.Machine, error) {
	if h.deps.UI == nil {
		return domain.Machine{}, fmt.Errorf("database pool not configured")
	}
	return h.deps.UI.GetOwnedMachine(ctx, actor, id)
}

// Makes the owner's machines read their deliveries again: messages held for a suspended
// subscription go out once it resumes.
func (h *Handler) WakeOwnerDeliveries(ctx context.Context, ownerUserID int64) {
	if h.deps.EventBus == nil || h.deps.UI == nil {
		return
	}
	ids, err := h.deps.UI.ListActiveOwnedMachineIDs(ctx, ownerUserID)
	if err != nil {
		return
	}
	for _, id := range ids {
		ch := fmt.Sprintf("machine_%d", id)
		ev, _ := ports.NewEvent(domain.LiveDeliveryResumed{}, ch, h.deps.Clock.Now().UTC())
		_ = h.deps.EventBus.Publish(ctx, ch, ev)
	}
}
