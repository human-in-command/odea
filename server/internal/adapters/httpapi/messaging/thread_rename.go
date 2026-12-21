package messaging

import (
	"net/http"
	"strings"
	"unicode/utf8"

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
	var body struct {
		Subject string `json:"subject"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	subj := strings.TrimSpace(body.Subject)
	if n := utf8.RuneCountInString(subj); n < 3 || n > 200 || strings.ContainsAny(subj, "\r\n") {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Thread subject must be a single line between 3 and 200 characters.",
			"Provide a valid subject.",
			apiv3.FieldProblem{Name: "subject", Problem: "must be 3..200 single-line characters"},
		))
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
