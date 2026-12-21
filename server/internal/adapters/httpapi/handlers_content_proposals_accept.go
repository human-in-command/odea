package httpapi

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleAcceptProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !rt.deps.DBReady {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := rt.acceptProposal(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	propJSON, err := rt.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blkJSON, err := rt.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalAcceptResponse{
		Proposal: propJSON,
		Block:    blkJSON,
		Woken:    rt.warnProposer(r.Context(), actor, threadID, proposalID, true),
	})
}

// acceptProposal applies an open proposal to its block through the content
// service and returns the block ID.
func (rt *Router) acceptProposal(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (int64, error) {
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return 0, err
	}
	return rt.deps.Content.AcceptProposal(ctx, actor, threadID, proposalID, actorAgentID, actorSessionID)
}
