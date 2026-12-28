package messaging

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type threadRenameResponse = apiv3.ThreadRenameResponse

func (h *Handler) HandleRenameThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !h.requireMessagingService(w, r) {
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body renameBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	subj, ref := domain.ValidateThreadRename(body.Subject)
	if ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	th, err := h.deps.LoadThreadForAction(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.RenameThreadParity(r.Context(), actor, th, threadID, subj)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadRenameResponse{
		Goal:            res.Goal,
		ID:              threadID,
		Renamed:         res.Renamed,
		State:           domain.ThreadState(th.State),
		Subject:         subj,
		SystemMessageID: res.SystemMessageID,
	})
}
