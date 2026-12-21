package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func (h *Handler) handleUICorrectBlock(
	w http.ResponseWriter,
	r *http.Request,
	actor domain.Actor,
	threadID, blockID int64,
	operation string,
	version int,
	content, caption, reason *string,
) {
	propID, err := h.correctBlock(r.Context(), actor, threadID, blockID, operation, version, content, caption, reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	propJSON, err := h.loadProposalJSON(r.Context(), actor, threadID, propID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blkJSON, err := h.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, blockCorrectedResponse{
		Proposal: propJSON,
		Block:    blkJSON,
		Woken: h.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockCorrection(who, bid, threadID, subject)
		}),
	})
}

// correctBlock applies an edit or an archive to a block as an accepted proposal
// through the content service, and returns the proposal id.
func (h *Handler) correctBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, operation string, version int, content, caption, reason *string) (int64, error) {
	if _, err := h.LoadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return 0, err
	}
	humanAgentID, _, _, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return 0, err
	}
	return h.deps.Content.CorrectBlock(ctx, actor, contentapp.CorrectBlockInput{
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
