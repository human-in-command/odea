package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) writeBlockCorrectedResponse(
	writer http.ResponseWriter,
	request *http.Request,
	actor domain.Actor,
	threadID, blockID, propID int64,
	woken []string,
) {
	propJSON, err := h.loadProposalJSON(request.Context(), actor, threadID, propID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	blkJSON, err := h.loadBlockJSON(request.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, blockCorrectedResponse{
		Proposal: propJSON,
		Block:    blkJSON,
		Woken:    woken,
	})
}
