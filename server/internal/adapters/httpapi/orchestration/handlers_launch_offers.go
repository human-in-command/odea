package orchestration

import (
	"net/http"
	"strconv"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// handleLaunchOffers lists what each machine offers to the launch described by
// the query. It launches nothing.
func (h *Handler) handleLaunchOffers(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	q := r.URL.Query()
	in := orchestrationapp.LaunchSessionInput{
		Tool:           q.Get("tool"),
		Level:          q.Get("level"),
		Repo:           q.Get("project"),
		CWD:            q.Get("folder"),
		Reasoning:      q.Get("effort"),
		Isolation:      q.Get("isolation"),
		PromptCacheTTL: q.Get("prompt_cache_ttl"),
		Because:        q.Get("because"),
	}
	// An empty model is the tool's default, like an absent one.
	in.Model = strings.TrimSpace(q.Get("model"))
	for name, into := range map[string]*int64{"thread_id": &in.ThreadID, "approved_by": &in.ApprovedBy} {
		raw := q.Get(name)
		if raw == "" {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"The query parameter "+name+" is not a positive number.",
				"Send "+name+" as a positive number, or leave it out.",
				apiv3.FieldProblem{Name: name, Problem: "not a positive number"},
			))
			return
		}
		*into = n
	}
	if in.ThreadID > 0 {
		if err := h.deps.VerifyThreadLaunchAccess(r.Context(), actor, in.ThreadID); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	facts, err := h.deps.LaunchMachineFacts(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	offers, err := h.deps.Orchestration.LaunchOffers(r.Context(), actor, in, facts)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, offers)
}
