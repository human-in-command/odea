package machines

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
)

type proposeRepositoryRequestJSON struct {
	Path    string `json:"path"`
	Machine string `json:"machine,omitempty"`
	Name    string `json:"name,omitempty"`
}

type proposeRepositoryResponseJSON struct {
	Status      domain.RepoProposalStatus `json:"status"`
	MachineID   int64                     `json:"machine_id"`
	Machine     string                    `json:"machine"`
	Key         string                    `json:"key"`
	Path        string                    `json:"path"`
	Name        string                    `json:"name"`
	State       domain.RepoProposalState  `json:"state"`
	RequestedAt *string                   `json:"requested_at"`
}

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
