package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleAcceptProposal(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !h.deps.DBReady {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	proposalID, err := httpx.ParsePositiveID(r.PathValue("proposal_id"), "proposal_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blockID, err := h.acceptProposal(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	propJSON, err := h.loadProposalJSON(r.Context(), actor, threadID, proposalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blkJSON, err := h.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, proposalAcceptResponse{
		Proposal: propJSON,
		Block:    blkJSON,
		Woken:    h.warnProposer(r.Context(), actor, threadID, proposalID, true),
	})
}

// acceptProposal applies an open proposal to its block through the content
// service and returns the block ID.
func (h *Handler) acceptProposal(ctx context.Context, actor domain.Actor, threadID, proposalID int64) (int64, error) {
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return 0, err
	}
	return h.deps.Content.AcceptProposal(ctx, actor, threadID, proposalID, actorAgentID, actorSessionID)
}
