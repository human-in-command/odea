package ui

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// MachineLaunchesElsewhereResponse is the updated launches_elsewhere flag of a machine.
type MachineLaunchesElsewhereResponse struct {
	ID                int64  `json:"id"`
	LaunchesElsewhere bool   `json:"launches_elsewhere"`
	Machine           string `json:"machine"`
}

// handleUISetMachineLaunchesElsewhere says whether the agents of a machine may launch
// sessions on its owner's other machines. Only the owner decides, signed in to the
// interface.
func (h *Handler) handleUISetMachineLaunchesElsewhere(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		LaunchesElsewhere *bool `json:"launches_elsewhere"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if body.LaunchesElsewhere == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"launches_elsewhere is required.",
			"Provide 'launches_elsewhere': true or false.",
			apiv3.FieldProblem{Name: "launches_elsewhere", Problem: "required"},
		))
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	ctx := r.Context()
	m, err := h.OwnedMachineFromPath(r, actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.UI.SetMachineLaunchesElsewhere(ctx, actor.UserID, m.ID, *body.LaunchesElsewhere); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, MachineLaunchesElsewhereResponse{
		ID:                m.ID,
		LaunchesElsewhere: *body.LaunchesElsewhere,
		Machine:           m.Name,
	})
}
