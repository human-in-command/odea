package content

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleListBlockVersions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// Verify thread readability via ListDecks/GetDeck-equivalent check.
	if _, err := h.deps.Content.ListDecks(r.Context(), actor, threadID, true, 1); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blk, err := h.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID and thread ID."))
			return
		}
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("load block %d: %w", blockID, err))
		return
	}
	versions, err := h.deps.Content.ListBlockVersions(r.Context(), blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("list block versions %d: %w", blockID, err))
		return
	}
	authors := make([]*domain.ActorIdentity, len(versions))
	for i := range versions {
		authors[i] = &versions[i].Author
	}
	httpx.MaskActorIdentitiesForViewer(r.Context(), h.deps.Reads, actor.UserID, authors...)
	items := make([]blockVersionItem, 0, len(versions))
	for _, v := range versions {
		items = append(items, blockVersionItem{
			Version:    v.Version,
			Operation:  domain.BlockVersionOperation(v.Operation),
			Content:    v.Content,
			Attachment: v.AttachmentID,
			PieceID:    v.AttachmentID,
			Caption:    v.Caption,
			Position:   v.Position,
			Archived:   v.Archived,
			Status:     v.Status,
			Proposal:   v.ProposalID,
			By:         httpx.ActorIdentityToJSON(v.Author),
			At:         v.At.UTC().Format(time.RFC3339Nano),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, blockVersionsResponse{Block: blk, Versions: items, Items: items, Total: len(items)})
}

func (h *Handler) handleAddBlock(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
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
	var body addBlockBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	choices, err := DecodeDeckChoices(body.Choices)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var writerWarnings []domain.DeckWarning
	blk, err := h.deps.Content.AddBlock(r.Context(), actor, threadID, deckID, contentapp.AddBlockInput{
		Type:         body.Type,
		Content:      body.Content,
		AttachmentID: body.Attachment,
		Caption:      body.Caption,
		Choices:      choices,
		Recommended:  body.Recommended,
		Beside:       body.Beside,
		Panel:        body.Panel,
		After:        body.After,
		Confirm:      body.Confirm,
		ToWrite:      body.ToWrite,
		Keep:         body.Keep,

		OnOtherWriter: h.collectWriterWarning(r.Context(), actor, &writerWarnings),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.MaskBlockIdentitiesForViewer(r.Context(), h.deps.Reads, actor.UserID, &blk)
	blocks := []BlockResponse{BlockToJSON(blk)}
	h.EnrichBlocksWithPreviousVerdicts(r.Context(), blocks)
	warnings, seesNow, err := h.deckWriteFeedback(r.Context(), actor, threadID, blk.DeckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, blockCreatedResponse{
		ID:                 blk.ID,
		DocumentID:         blk.DeckID,
		Type:               domain.BlockType(blk.Type),
		Position:           blk.Position,
		Round:              blk.Round,
		Version:            blk.Version,
		Block:              blocks[0],
		HumanSeesChangeNow: seesNow,
		Warnings:           append(warnings, writerWarnings...),
	})
}

func (h *Handler) handleSetBlockStatus(w http.ResponseWriter, r *http.Request) {
	if changed, _, ok := h.setBlockStatus(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, changed)
	}
}

func (h *Handler) setBlockStatus(w http.ResponseWriter, r *http.Request) (blockChangedResponse, deckGesture, bool) {
	var none blockChangedResponse
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	var body blockStatusBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	round, ok := h.readerRound(w, r)
	if !ok {
		return none, deckGesture{}, false
	}
	blk, woken, err := h.deps.Content.SetBlockStatus(r.Context(), actor, threadID, blockID, contentapp.SetBlockStatusInput{
		Status:  body.Status,
		Version: body.Version,
		Round:   round,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	gesture := deckGesture{threadID: threadID, deckID: blk.DeckID, round: round}
	httpx.MaskBlockIdentitiesForViewer(r.Context(), h.deps.Reads, actor.UserID, &blk)
	return blockChangedResponse{Block: BlockToJSON(blk), Woken: woken}, gesture, true
}

func (h *Handler) loadBlockJSON(ctx context.Context, actor domain.Actor, threadID, blockID int64) (BlockResponse, error) {
	if h.deps.Content == nil {
		return BlockResponse{}, fmt.Errorf("content service not configured")
	}
	b, err := h.deps.Content.GetBlockView(ctx, actor, threadID, blockID)
	if err != nil {
		return BlockResponse{}, err
	}
	httpx.MaskBlockIdentitiesForViewer(ctx, h.deps.Reads, actor.UserID, &b)
	blocks := []BlockResponse{BlockToJSON(b)}
	h.EnrichBlocksWithPreviousVerdicts(ctx, blocks)
	return blocks[0], nil
}

func (h *Handler) deckWriteFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64) ([]domain.DeckWarning, bool, error) {
	deck, err := h.deps.Content.GetDeck(ctx, actor, threadID, deckID, false)
	if err != nil {
		return nil, false, err
	}
	return domain.DeckWarnings(deck), h.humanSeesDeckChangeNow(ctx, actor, threadID, deck), nil
}

func (h *Handler) humanSeesDeckChangeNow(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) bool {
	if !domain.HumanSeesDeckChangeNow(deck, domain.ThreadStateOpen) {
		return false
	}
	thread, err := h.LoadThreadForDeckAction(ctx, actor, threadID, false)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.Warn("human visibility thread lookup failed", "thread_id", threadID, "document_id", deck.ID, "err", err)
		}
		return false
	}
	return domain.HumanSeesDeckChangeNow(deck, thread.State)
}
