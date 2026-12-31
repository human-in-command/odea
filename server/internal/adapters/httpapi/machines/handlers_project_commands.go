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

func applyPendingProjectCommands(actor domain.Actor, machines []machineOverviewJSON, counts map[int64]int) {
	if actor.Kind != domain.ActorOperator {
		return
	}
	for index := range machines {
		if machines[index].Mine {
			machines[index].PendingProjectCommands = counts[machines[index].ID]
		}
	}
}

func (h *Handler) handleReportProjectCommands(writer http.ResponseWriter, request *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(writer, request, h.deps.Logger)
	if !ok {
		return
	}
	var report apiv3.ProjectCommandsReport
	if err := httpx.DecodeJSON(writer, request, &report, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	verdicts, err := h.deps.Machines.ReportProjectCommands(request.Context(), actor, report, h.deps.Clock.Now())
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, apiv3.ProjectCommandsVerdicts{Verdicts: verdicts})
}

func (h *Handler) handleListProjectCommands(writer http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	machineID, err := httpx.ParsePositiveID(request.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	sets, err := h.deps.Machines.ListProjectCommands(request.Context(), actor, machineID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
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
	httpx.WriteJSON(writer, http.StatusOK, out)
}

func (h *Handler) handleApproveProjectCommands(writer http.ResponseWriter, request *http.Request) {
	h.decideProjectCommands(writer, request, true)
}

func (h *Handler) handleWithdrawProjectCommands(writer http.ResponseWriter, request *http.Request) {
	h.decideProjectCommands(writer, request, false)
}

func (h *Handler) decideProjectCommands(writer http.ResponseWriter, request *http.Request, approve bool) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body projectCommandsDecisionBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	err = h.deps.Machines.DecideProjectCommands(request.Context(), actor, body.MachineID, domain.ProjectCommandDecision{
		Folder: body.Folder, Fingerprint: body.Fingerprint, Approve: approve, DecidedAt: h.deps.Clock.Now().UTC(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, projectCommandsDecidedJSON{OK: true})
}
