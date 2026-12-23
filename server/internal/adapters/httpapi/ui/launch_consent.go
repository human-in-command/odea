package ui

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// handleUIGiveLaunchConsent records the consent the signed-in owner gives for a
// tool of one of their machines. The answer says it is on its way: only the
// connector's next declaration says it is given.
func (h *Handler) handleUIGiveLaunchConsent(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	machineID, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Tool string `json:"tool"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if strings.TrimSpace(body.Tool) == "" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"tool is required.",
			"Name the installed tool that waits for the consent.",
			apiv3.FieldProblem{Name: "tool", Problem: "required"},
		))
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	given, err := h.deps.UI.GiveLaunchConsent(r.Context(), actor, machineID, body.Tool)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.wakeConsentConnector(r.Context(), given.MachineID, given.Request.ActionID)
	httpx.WriteJSON(w, http.StatusOK, given.Request)
}

func (h *Handler) wakeConsentConnector(ctx context.Context, machineID, actionID int64) {
	if h.deps.EventBus == nil {
		return
	}
	now := h.deps.Clock.Now().UTC()
	ev, err := ports.NewEvent(domain.LiveActionRequested{ActionID: actionID, MachineID: machineID, Type: apiv3.ActionLaunchConsentGive}, "", now)
	if err != nil {
		return
	}
	// Best effort: the connector also reads its actions on its own.
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("actions_machine_%d", machineID), ev)
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("connector_machine_%d", machineID), ev)
}

// forYouLaunchConsents reads the consent cards; a failed read shows none, like
// the other sections.
func (h *Handler) forYouLaunchConsents(ctx context.Context, userID int64) []apiv3.LaunchConsentCard {
	if h.deps.UI == nil {
		return make([]apiv3.LaunchConsentCard, 0)
	}
	cards, err := h.deps.UI.LaunchConsentCards(ctx, userID)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "launch consent cards could not be read", "error", err)
		}
		return make([]apiv3.LaunchConsentCard, 0)
	}
	return cards
}
