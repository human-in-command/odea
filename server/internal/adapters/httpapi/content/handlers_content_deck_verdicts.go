package content

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// deckVerdictsResponse lists the blocks a grouped call decided, in the order sent.
type deckVerdictsResponse struct {
	Blocks []BlockResponse         `json:"blocks"`
	Reader *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

// handleUIDeckVerdicts sets the human's verdicts on several panels of a deck, all or
// none. It wakes no one: the answer leaves with the feedback.
func (h *Handler) handleUIDeckVerdicts(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body verdictsBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	round, ok := h.readerRound(w, r)
	if !ok {
		return
	}
	in := make([]contentapp.BlockVerdictInput, len(body.Verdicts))
	for i, v := range body.Verdicts {
		in[i] = contentapp.BlockVerdictInput{BlockID: v.BlockID, Status: v.Status, Version: v.Version, Round: round}
	}
	blocks, err := h.deps.Content.SetBlockVerdicts(r.Context(), actor, threadID, deckID, in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := deckVerdictsResponse{Blocks: make([]BlockResponse, len(blocks))}
	for i, b := range blocks {
		httpx.MaskActorIdentitiesForViewer(r.Context(), h.deps.Reads, actor.UserID, &b.Claim.Writer)
		out.Blocks[i] = BlockToJSON(b)
	}
	out.Reader = h.deckReader(r.Context(), actor, deckGesture{threadID: threadID, deckID: deckID, round: round})
	httpx.WriteJSON(w, http.StatusOK, out)
}
