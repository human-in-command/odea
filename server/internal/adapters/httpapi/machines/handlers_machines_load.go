package machines

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// machinesLoad reads the load of the machines of the overview. A machine that
// never reported one has no entry. A failed read is reported to the caller, which
// names it in unread: the overview still answers, without the loads.
func (h *Handler) machinesLoad(ctx context.Context, now time.Time, snap machines.MachinesOverviewSnapshot) (map[int64]*apiv3.MachineLoad, bool) {
	if h.deps.MachineLoad == nil || len(snap.Machines) == 0 {
		return nil, false
	}
	ids := make([]int64, 0, len(snap.Machines))
	for _, mr := range snap.Machines {
		ids = append(ids, mr.ID)
	}
	samples, err := h.deps.MachineLoad.ListMachineLoad(ctx, ids, now.Add(-apiv3.MachineLoadWindow))
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.Warn("machine load read failed", slog.Any("error", err))
		}
		return nil, true
	}
	out := make(map[int64]*apiv3.MachineLoad, len(samples))
	for id, s := range samples {
		if load := domain.BuildMachineLoad(now, s); load != nil {
			out[id] = load
		}
	}
	return out, false
}

// machineLoadMaxBytes bounds a batch of up to 60 minutes with up to 32 GPUs each.
const machineLoadMaxBytes = 1 << 20

// handlePutMachineLoad stores the minutes a connector measured on its machine.
// The machine is the one of the token: a connector cannot write another
// machine's load. The server checks the minutes against its clock and the
// shared bounds, all or nothing.
func (h *Handler) handlePutMachineLoad(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var req apiv3.MachineLoadBatchRequest
	if err := httpx.DecodeJSON(w, r, &req, machineLoadMaxBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	samples, err := domain.ParseMachineLoadBatch(h.deps.Clock.Now(), req.Minutes)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	accepted, err := h.deps.MachineLoad.AddMachineLoad(r.Context(), actor.MachineID, samples)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.MachineLoadBatchResponse{Accepted: int(accepted)})
}
