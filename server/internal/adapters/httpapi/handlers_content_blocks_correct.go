package httpapi

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
)

func (rt *Router) handleUICorrectBlock(
	w http.ResponseWriter,
	r *http.Request,
	actor domain.Actor,
	threadID, blockID int64,
	operation string,
	version int,
	content, caption, reason *string,
) {
	propID, err := rt.correctBlock(r.Context(), actor, threadID, blockID, operation, version, content, caption, reason)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	propJSON, err := rt.loadProposalJSON(r.Context(), actor, threadID, propID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blkJSON, err := rt.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, blockCorrectedResponse{
		Proposal: propJSON,
		Block:    blkJSON,
		Woken: rt.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockCorrection(who, bid, threadID, subject)
		}),
	})
}

// correctBlock applies an edit or an archive to a block as an accepted proposal
// through the content service, and returns the proposal id.
func (rt *Router) correctBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, operation string, version int, content, caption, reason *string) (int64, error) {
	if _, err := rt.loadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return 0, err
	}
	humanAgentID, _, _, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return 0, err
	}
	return rt.deps.Content.CorrectBlock(ctx, actor, app.CorrectBlockInput{
		ThreadID:     threadID,
		BlockID:      blockID,
		HumanAgentID: humanAgentID,
		Operation:    operation,
		Version:      version,
		Content:      content,
		Caption:      caption,
		Reason:       reason,
	})
}
