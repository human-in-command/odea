package ui

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type toolUpdateRequester interface {
	RequestToolUpdate(ctx context.Context, actor domain.Actor, machineID int64, tool string, now time.Time) (domain.ToolUpdateRequested, error)
}

// MachineToolUpdateResponse is the update in progress; its end is read from the action.
type MachineToolUpdateResponse struct {
	ActionID int64                 `json:"action_id"`
	State    apiv3.ToolUpdateState `json:"state"`
}

func (h *Handler) handleUIRequestToolUpdate(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	machineID, err := httpx.ParsePositiveID(r.PathValue("machine_id"), "machine_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.ToolUpdates == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	now := h.deps.Clock.Now().UTC()
	requested, err := h.deps.ToolUpdates.RequestToolUpdate(r.Context(), actor, machineID, r.PathValue("tool"), now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.wakeToolUpdateConnector(r.Context(), requested, now)
	httpx.WriteJSON(w, http.StatusOK, MachineToolUpdateResponse{ActionID: requested.ActionID, State: requested.State})
}

func (h *Handler) wakeToolUpdateConnector(ctx context.Context, requested domain.ToolUpdateRequested, now time.Time) {
	if h.deps.EventBus == nil {
		return
	}
	ev, err := ports.NewEvent(domain.LiveActionRequested{ActionID: requested.ActionID, MachineID: requested.MachineID, Type: domain.ActionTypeHostToolUpdate}, "", now)
	if err != nil {
		return
	}
	// Best effort: the connector also reads its actions on its own.
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("actions_machine_%d", requested.MachineID), ev)
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("connector_machine_%d", requested.MachineID), ev)
}
