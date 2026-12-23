package machines

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type proposeRepositoryRequestJSON struct {
	_       struct{} `api:"name=ProposeRepositoryIn"`
	Path    string   `json:"path" api:"required,max=1024,min=1"`
	Machine string   `json:"machine,omitempty" api:"null,max=63"`
	Name    string   `json:"name,omitempty" api:"null,max=200"`
}

type proposeRepositoryResponseJSON = apiv3.ProposeRepositoryResponse

func (h *Handler) handleProposeRepository(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if ref := domain.ValidateProposeRepoActor(actor); ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	var body proposeRepositoryRequestJSON
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.deps.DBReady || h.deps.Machines == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("machines service not configured"))
		return
	}
	res, err := h.deps.Machines.ProposeRepository(r.Context(), actor, machinesapp.ProposeRepositoryInput{
		Path:    body.Path,
		Machine: body.Machine,
		Name:    body.Name,
		Now:     h.deps.Clock.Now().UTC(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Recorded && res.RequestedAt != nil {
		h.recordAndPublishRepoApprovalRequested(
			r.Context(),
			res.OwnerUserID,
			res.MachineID,
			res.Machine,
			res.Key,
			res.Path,
			res.Name,
			actor.AgentType,
			*res.RequestedAt,
		)
	}
	httpx.WriteJSON(w, http.StatusOK, proposeRepositoryResponseJSON{
		Status:      res.Status,
		MachineID:   res.MachineID,
		Machine:     res.Machine,
		Key:         res.Key,
		Path:        res.Path,
		Name:        res.Name,
		State:       res.State,
		RequestedAt: httpx.NullableTimeStr(res.RequestedAt),
	})
}
