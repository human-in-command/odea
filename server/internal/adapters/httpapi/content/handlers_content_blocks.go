package content

import (
	"context"
	"encoding/json"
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
	var body struct {
		Type        string            `json:"type"`
		Content     string            `json:"content"`
		Attachment  *int64            `json:"attachment"`
		Caption     string            `json:"caption"`
		Choices     []json.RawMessage `json:"choices"`
		Recommended *int              `json:"recommended"`
		Beside      bool              `json:"beside"`
		Panel       *int64            `json:"panel"` // the block that opens the panel this one joins
		After       *int64            `json:"after"`
		Confirm     bool              `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	choices, err := DecodeDeckChoices(body.Choices)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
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
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blocks := []BlockResponse{BlockToJSON(blk)}
	h.EnrichBlocksWithPreviousVerdicts(r.Context(), blocks)
	warnings, err := h.deckWarnings(r.Context(), actor, threadID, blk.DeckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, blockCreatedResponse{
		ID:         blk.ID,
		DocumentID: blk.DeckID,
		Type:       domain.BlockType(blk.Type),
		Position:   blk.Position,
		Round:      blk.Round,
		Version:    blk.Version,
		Block:      blocks[0],
		Warnings:   warnings,
	})
}

func (h *Handler) handleSetBlockStatus(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Status  *string `json:"status"`
		Version int     `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// Read before the write: a failed read refuses it, with nothing done.
	reviewing, err := h.isHumanReviewingHumanDeck(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blk, err := h.deps.Content.SetBlockStatus(r.Context(), actor, threadID, blockID, contentapp.SetBlockStatusInput{
		Status:  body.Status,
		Version: body.Version,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	statusLabel := ""
	if blk.Status != nil {
		statusLabel = domain.BlockStatusLabel(*blk.Status, blk.Choices)
	}
	woken := []string{}
	if !reviewing {
		woken = h.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockStatus(who, bid, statusLabel, threadID, subject)
		})
	}
	httpx.WriteJSON(w, http.StatusOK, blockChangedResponse{Block: BlockToJSON(blk), Woken: woken})
}

func (h *Handler) loadBlockJSON(ctx context.Context, actor domain.Actor, threadID, blockID int64) (BlockResponse, error) {
	if h.deps.Content == nil {
		return BlockResponse{}, fmt.Errorf("content service not configured")
	}
	b, err := h.deps.Content.GetBlockView(ctx, actor, threadID, blockID)
	if err != nil {
		return BlockResponse{}, err
	}
	blocks := []BlockResponse{BlockToJSON(b)}
	h.EnrichBlocksWithPreviousVerdicts(ctx, blocks)
	return blocks[0], nil
}

// deckWarnings lists what the deck, as it now reads, still lacks.
func (h *Handler) deckWarnings(ctx context.Context, actor domain.Actor, threadID, deckID int64) ([]domain.DeckWarning, error) {
	deck, err := h.deps.Content.GetDeck(ctx, actor, threadID, deckID, false)
	if err != nil {
		return nil, err
	}
	return domain.DeckWarnings(deck), nil
}
