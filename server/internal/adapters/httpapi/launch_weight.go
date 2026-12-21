package httpapi

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// toolAccountWeightResponse is the updated launch weight of an account's provider.
type toolAccountWeightResponse struct {
	AccountID int64               `json:"account_id"`
	Provider  string              `json:"provider"`
	Weight    domain.LaunchWeight `json:"weight"`
}

// handleUISetToolAccountWeight sets how often the owner wants a subscription picked
// against their others (domain/launch_share.go). It holds for the account's provider.
func (rt *Router) handleUISetToolAccountWeight(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	accountID, err := httpx.ParsePositiveID(r.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Weight string `json:"weight"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	provider, weight, err := rt.deps.UI.SetToolAccountLaunchWeight(r.Context(), actor, accountID, body.Weight)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toolAccountWeightResponse{AccountID: accountID, Provider: provider, Weight: weight})
}
