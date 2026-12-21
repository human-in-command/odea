package ui

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// ToolAccountWeightResponse is the updated launch weight of an account's provider.
type ToolAccountWeightResponse struct {
	AccountID int64               `json:"account_id"`
	Provider  string              `json:"provider"`
	Weight    domain.LaunchWeight `json:"weight"`
}

// handleUISetToolAccountWeight sets how often the owner wants a subscription picked
// against their others (domain/launch_share.go). It holds for the account's provider.
func (h *Handler) handleUISetToolAccountWeight(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	accountID, err := httpx.ParsePositiveID(r.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Weight string `json:"weight"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	provider, weight, err := h.deps.UI.SetToolAccountLaunchWeight(r.Context(), actor, accountID, body.Weight)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToolAccountWeightResponse{AccountID: accountID, Provider: provider, Weight: weight})
}
