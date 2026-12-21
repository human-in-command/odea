package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// ownedMachineFromPath reads the {id} of the route and returns that machine.
func (rt *Router) ownedMachineFromPath(r *http.Request, actor domain.Actor) (domain.Machine, error) {
	id, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		return domain.Machine{}, err
	}
	return rt.ownedMachine(r.Context(), actor, id)
}

// ownedMachine returns the machine of this id when the actor owns it.
func (rt *Router) ownedMachine(ctx context.Context, actor domain.Actor, id int64) (domain.Machine, error) {
	if rt.deps.UI == nil {
		return domain.Machine{}, fmt.Errorf("database pool not configured")
	}
	return rt.deps.UI.GetOwnedMachine(ctx, actor, id)
}

// wakeOwnerDeliveries makes the owner's machines read their deliveries again, so that
// messages held for a suspended subscription go out as soon as it is resumed.
func (rt *Router) wakeOwnerDeliveries(ctx context.Context, ownerUserID int64) {
	if rt.deps.EventBus == nil || rt.deps.UI == nil {
		return
	}
	ids, err := rt.deps.UI.ListActiveOwnedMachineIDs(ctx, ownerUserID)
	if err != nil {
		return
	}
	for _, id := range ids {
		ch := fmt.Sprintf("machine_%d", id)
		_ = rt.deps.EventBus.Publish(ctx, ch, ports.Event{
			Channel:    ch,
			Type:       "delivery.resumed",
			Payload:    json.RawMessage(`{}`),
			OccurredAt: rt.deps.Clock.Now().UTC(),
		})
	}
}
