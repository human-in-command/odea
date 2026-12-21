package messaging

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// threadGoalResultResponse is a thread goal after a set or confirm call.
type threadGoalResultResponse = httpx.ThreadGoalResultResponse

func ThreadGoalResultJSON(res domain.ThreadGoalResult, includeHint bool) threadGoalResultResponse {
	reviewedAt := res.ReviewedAt.UTC()
	resp := threadGoalResultResponse{
		Confirmed:       res.Confirmed,
		Goal:            res.Goal,
		GoalDate:        domain.GoalShortDate(&reviewedAt),
		GoalReviewedAt:  reviewedAt.Format(time.RFC3339Nano),
		GoalReviewedBy:  httpx.OptionalString(res.ReviewedBy),
		ID:              res.ThreadID,
		State:           domain.ThreadState(res.State),
		Subject:         res.Subject,
		SystemMessageID: res.SystemMessageID,
	}
	if includeHint {
		resp.Hint = DetectVolatileGoalHint(res.Goal)
	}
	return resp
}

func (h *Handler) HandleSetThreadGoal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if h.deps.Messaging == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Goal string `json:"goal"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.SetThreadGoal(r.Context(), actor, threadID, body.Goal, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ThreadGoalResultJSON(res, true))
}

func (h *Handler) HandleConfirmThreadGoal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if h.deps.Messaging == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.ConfirmThreadGoal(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ThreadGoalResultJSON(res, false))
}
