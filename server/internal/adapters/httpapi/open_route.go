package httpapi

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
)

func (rt *Router) serveOpenRoute(writer http.ResponseWriter, request *http.Request, pattern string) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if refusal := actor.AccountKind.AreaRefusal(httpx.AccountAreaOf(pattern)); refusal != nil {
		httpx.WriteError(writer, request, rt.deps.Logger, refusal)
		return
	}
	if rt.contentHandler != nil && !rt.contentHandler.LetsThreadItemThrough(writer, request) {
		return
	}
	rt.mux.ServeHTTP(writer, request)
}
