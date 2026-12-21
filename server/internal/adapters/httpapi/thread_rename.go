package httpapi

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// threadRenameResponse is a thread after a rename call. Fields follow the
// sorted JSON names, the order the former map encoder used.
type threadRenameResponse struct {
	Goal            string             `json:"goal"`
	ID              int64              `json:"id"`
	Renamed         bool               `json:"renamed"`
	State           domain.ThreadState `json:"state"`
	Subject         string             `json:"subject"`
	SystemMessageID *int64             `json:"system_message_id,omitempty"`
}

func (rt *Router) handleRenameThread(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !rt.requireMessagingService(w, r) {
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Subject string `json:"subject"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	subj := strings.TrimSpace(body.Subject)
	if n := utf8.RuneCountInString(subj); n < 3 || n > 200 || strings.ContainsAny(subj, "\r\n") {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Thread subject must be a single line between 3 and 200 characters.",
			"Provide a valid subject.",
			apiv3.FieldProblem{Name: "subject", Problem: "must be 3..200 single-line characters"},
		))
		return
	}
	th, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.Messaging.RenameThreadParity(r.Context(), actor, th, threadID, subj)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
