package messaging

import (
	"errors"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleGetMessage(writer http.ResponseWriter, req *http.Request) {
	ctx, timer := httpx.NewStageTimer(req.Context())
	req = req.WithContext(ctx)
	actor, _ := httpx.ActorFromContext(req.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(writer, req, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	messageID, err := httpx.ParsePositiveID(req.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	query := req.URL.Query()
	includeHidden := query.Get("hidden") == "true" || query.Get("hidden") == "1"
	res, err := h.deps.Messaging.GetSingleMessage(req.Context(), actor, messageID, includeHidden)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	timer.Mark("get_message")
	pageResp, err := h.buildMessagesPageJSON(req.Context(), actor, res.Thread.ID, messagingapp.MessagePage{
		Items:     []domain.Message{res.Message},
		Total:     1,
		ReadsFrom: res.ReadsFrom,
	})
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	if len(pageResp.Items) == 0 {
		httpx.WriteError(writer, req, h.deps.Logger, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Message %d was not found.", messageID),
			"Verify the message identifier.",
		))
		return
	}
	item := pageResp.Items[0]
	resp := messageDetailResponse{
		messageItemResponse: item,
		Thread: apiv3.MessageDetailThread{
			ID:      res.Thread.ID,
			Subject: res.Thread.Subject,
			State:   apiv3.ThreadState(res.Thread.State),
		},
	}
	if item.Kind == domain.MessageKindRequest && !item.Deleted && (!item.Hidden || includeHidden) {
		row, err := h.loadRequestRow(req.Context(), messageID)
		if err == nil {
			ans := buildRequestAnswer(actor, row)
			if ans != nil && ans.AnsweredBy != nil && row.answeredByID > 0 {
				namer := h.reads().AgentNamerFor(req.Context(), actor.UserID, row.answeredByID)
				ans.AnsweredBy = maskRequestIdentity(ans.AnsweredBy, row.answeredByID, namer)
			}
			resp.Answer = ans
			resp.Removal = buildRequestRemoval(row)
		} else {
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Status != http.StatusNotFound {
				httpx.WriteError(writer, req, h.deps.Logger, err)
				return
			}
		}
	}
	httpx.WriteJSON(writer, http.StatusOK, resp)
}
