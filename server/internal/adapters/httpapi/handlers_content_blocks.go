package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleListBlockVersions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	// Verify thread readability via ListDecks/GetDeck-equivalent check.
	if _, err := rt.deps.Content.ListDecks(r.Context(), actor, threadID, true, 1); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blk, err := rt.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID and thread ID."))
			return
		}
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("load block %d: %w", blockID, err))
		return
	}
	versions, err := rt.deps.Content.ListBlockVersions(r.Context(), blockID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("list block versions %d: %w", blockID, err))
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
			By:         actorIdentityToJSON(v.Author),
			At:         v.At.UTC().Format(time.RFC3339Nano),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, blockVersionsResponse{Block: blk, Versions: items, Items: items, Total: len(items)})
}

func (rt *Router) handleAddBlock(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Type       string            `json:"type"`
		Content    string            `json:"content"`
		Attachment *int64            `json:"attachment"`
		Caption    string            `json:"caption"`
		Choices    []json.RawMessage `json:"choices"`
		Beside     bool              `json:"beside"`
		Panel      *int64            `json:"panel"` // the block that opens the panel this one joins
		After      *int64            `json:"after"`
		Confirm    bool              `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	choices, err := decodeDeckChoices(body.Choices)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blk, err := rt.deps.Content.AddBlock(r.Context(), actor, threadID, deckID, app.AddBlockInput{
		Type:         body.Type,
		Content:      body.Content,
		AttachmentID: body.Attachment,
		Caption:      body.Caption,
		Choices:      choices,
		Beside:       body.Beside,
		Panel:        body.Panel,
		After:        body.After,
		Confirm:      body.Confirm,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blocks := []blockResponse{blockToJSON(blk)}
	rt.enrichBlocksWithPreviousVerdicts(r.Context(), blocks)
	httpx.WriteJSON(w, http.StatusCreated, blockCreatedResponse{
		ID:         blk.ID,
		DocumentID: blk.DeckID,
		Type:       domain.BlockType(blk.Type),
		Position:   blk.Position,
		Round:      blk.Round,
		Version:    blk.Version,
		Block:      blocks[0],
	})
}

func (rt *Router) handleSetBlockStatus(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Status  *string `json:"status"`
		Version int     `json:"version"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blk, err := rt.deps.Content.SetBlockStatus(r.Context(), actor, threadID, blockID, app.SetBlockStatusInput{
		Status:  body.Status,
		Version: body.Version,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	statusLabel := ""
	if blk.Status != nil {
		statusLabel = domain.BlockStatusLabel(*blk.Status, blk.Choices)
	}
	woken := []string{}
	if !rt.isHumanReviewingHumanDeck(r.Context(), actor, threadID, blockID) {
		woken = rt.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockStatus(who, bid, statusLabel, threadID, subject)
		})
	}
	httpx.WriteJSON(w, http.StatusOK, blockChangedResponse{Block: blockToJSON(blk), Woken: woken})
}

func (rt *Router) loadBlockJSON(ctx context.Context, actor domain.Actor, threadID, blockID int64) (blockResponse, error) {
	if rt.deps.Content == nil {
		return blockResponse{}, fmt.Errorf("content service not configured")
	}
	b, err := rt.deps.Content.GetBlockView(ctx, actor, threadID, blockID)
	if err != nil {
		return blockResponse{}, err
	}
	blocks := []blockResponse{blockToJSON(b)}
	rt.enrichBlocksWithPreviousVerdicts(ctx, blocks)
	return blocks[0], nil
}
