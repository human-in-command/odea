package httpapi

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
)

// threadAccessSetResponse is a thread after an access change. Fields follow
// the sorted JSON names, the order the former map encoder used.
type threadAccessSetResponse struct {
	Access  domain.ThreadAccess `json:"access"`
	Changed bool                `json:"changed"`
	ID      int64               `json:"id"`
}

func (rt *Router) handleSetThreadAccess(w http.ResponseWriter, r *http.Request) {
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
		Access string `json:"access"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	acc, err := app.NormalizeThreadAccessMode(body.Access)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	th, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.Messaging.SetThreadAccessParity(r.Context(), actor, th, threadID, acc)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadAccessSetResponse{
		Access:  res.Access,
		Changed: res.Changed,
		ID:      threadID,
	})
}
