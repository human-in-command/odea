package machines

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type projectCommandSetJSON struct {
	Project     string                    `json:"project"`
	Folder      string                    `json:"folder"`
	Fingerprint string                    `json:"fingerprint"`
	State       apiv3.ProjectCommandState `json:"state"`
	Commands    []apiv3.ProjectCommand    `json:"commands"`
	ApprovedAt  *string                   `json:"approved_at"`
}

type projectCommandsJSON struct {
	Projects []projectCommandSetJSON `json:"projects"`
}

type projectCommandsDecidedJSON struct {
	OK bool `json:"ok"`
}

func (h *Handler) handleReportProjectCommands(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var report apiv3.ProjectCommandsReport
	if err := httpx.DecodeJSON(w, r, &report, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	verdicts, err := h.deps.Machines.ReportProjectCommands(r.Context(), actor, report, h.deps.Clock.Now())
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ProjectCommandsVerdicts{Verdicts: verdicts})
}

func (h *Handler) handleListProjectCommands(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	machineID, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sets, err := h.deps.Machines.ListProjectCommands(r.Context(), actor, machineID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := projectCommandsJSON{Projects: []projectCommandSetJSON{}}
	for _, set := range sets {
		row := projectCommandSetJSON{Project: set.Project, Folder: set.Folder, Fingerprint: set.Fingerprint,
			State: set.State(), Commands: set.Commands}
		if set.ApprovedAt != nil {
			row.ApprovedAt = new(set.ApprovedAt.UTC().Format(time.RFC3339))
		}
		out.Projects = append(out.Projects, row)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) handleApproveProjectCommands(w http.ResponseWriter, r *http.Request) {
	h.decideProjectCommands(w, r, true)
}

func (h *Handler) handleWithdrawProjectCommands(w http.ResponseWriter, r *http.Request) {
	h.decideProjectCommands(w, r, false)
}

func (h *Handler) decideProjectCommands(w http.ResponseWriter, r *http.Request, approve bool) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body projectCommandsDecisionBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	err = h.deps.Machines.DecideProjectCommands(r.Context(), actor, body.MachineID, domain.ProjectCommandDecision{
		Folder: body.Folder, Fingerprint: body.Fingerprint, Approve: approve, DecidedAt: h.deps.Clock.Now().UTC(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, projectCommandsDecidedJSON{OK: true})
}
