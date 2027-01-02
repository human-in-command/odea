package runtime

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type deliverTaskResponseJSON = apiv3.DeliverTaskResponse

func (h *handler) handleDeliverTask(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body deliverTaskBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Runtime.DeliverTask(r.Context(), actor, runtimeapp.DeliverTaskInput{
		ThreadID: body.ThreadID,
		Output:   body.Output,
		Blocked:  body.Blocked,
		Summary:  body.Summary,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := deliverTaskResponseJSON{
		Status:    domain.TaskDeliveryStatus(res.Status),
		ThreadID:  res.ThreadID,
		MessageID: res.Message.ID,
		Message:   httpx.MessageToJSON(res.Message, actor),
	}
	if res.Termination.ID > 0 {
		term := httpx.ActionToJSONFor(actor, res.Termination)
		resp.Termination = &term
		termID := res.Termination.ID
		resp.TerminationActionID = &termID
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}
