package content

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleListDeckRemarks(w http.ResponseWriter, r *http.Request) {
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
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	limit := httpx.QueryInt(r, "limit", apiv3.PageLimitDefault)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	var afterID int64
	if rawAfter := strings.TrimSpace(r.URL.Query().Get("after")); rawAfter != "" {
		if parsed, pErr := strconv.ParseInt(rawAfter, 10, 64); pErr == nil && parsed > 0 {
			afterID = parsed
		}
	}
	items, total, err := h.loadDeckRemarkPage(r.Context(), actor, threadID, deck.ID, afterID, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := deckRemarkListResponse{Items: items, Total: total, HasMore: len(items) > limit}
	if resp.HasMore {
		resp.Items = items[:limit]
		resp.NextCursor = httpx.PtrOf(strconv.FormatInt(resp.Items[len(resp.Items)-1].ID, 10))
	}
	if len(resp.Items) > 0 {
		refTexts := make([]string, 0, len(resp.Items))
		for _, it := range resp.Items {
			if it.Body != "" {
				refTexts = append(refTexts, it.Body)
			}
		}
		resp.Refs = h.reads().ResolveTextRefs(r.Context(), actor, refTexts...)
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// loadDeckRemarkPage reads one page of the remarks of a deck, in id order, from the
// threads the actor can read. It returns the page, which holds one more row than
// the limit when there is a next page, and the total number of remarks readable.
func (h *Handler) loadDeckRemarkPage(ctx context.Context, actor domain.Actor, threadID, deckID, afterID int64, limit int) ([]deckRemarkItem, int, error) {
	rows, total, err := h.deps.Content.LoadDeckRemarkPage(ctx, actor, threadID, deckID, afterID, limit)
	if err != nil {
		return nil, 0, err
	}
	items := make([]deckRemarkItem, 0, len(rows))
	for _, row := range rows {
		rm := row.Remark
		anchor, anchorState := deckRemarkAnchor(rm.Anchor, rm.AnchorVersion, row.BlockVersion)
		httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, actor.UserID, &rm.Author)
		items = append(items, deckRemarkItem{
			ID:            rm.ID,
			Block:         rm.BlockID,
			BlockID:       rm.BlockID,
			ThreadID:      rm.ThreadID,
			Body:          rm.Body,
			Author:        httpx.ActorIdentityToJSON(rm.Author),
			CreatedAt:     rm.At.UTC().Format(time.RFC3339Nano),
			Anchor:        anchor,
			AnchorVersion: rm.AnchorVersion,
			AnchorState:   anchorState,
			ResolvedAt:    httpx.TimeTextOrNil(rm.ResolvedAt),
			ResolvedBy:    rm.ResolvedBy,
		})
	}
	return items, total, nil
}

func (h *Handler) handleAddDeckRemark(w http.ResponseWriter, r *http.Request) {
	if created, _, ok := h.addDeckRemark(w, r); ok {
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}

// deckRemarkPath is the thread and deck a deck remark is posted on.
type deckRemarkPath struct {
	threadID int64
	deckID   int64
}

// parseDeckRemarkPath reads the path before the body: a bad identifier is refused
// before the body is decoded, as the public route always did.
func (h *Handler) parseDeckRemarkPath(writer http.ResponseWriter, request *http.Request) (deckRemarkPath, bool) {
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckRemarkPath{}, false
	}
	deckID, err := httpx.ParsePositiveID(request.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return deckRemarkPath{}, false
	}
	return deckRemarkPath{threadID: threadID, deckID: deckID}, true
}

func (h *Handler) addDeckRemark(w http.ResponseWriter, r *http.Request) (globalRemarkCreatedResponse, deckGesture, bool) {
	path, ok := h.parseDeckRemarkPath(w, r)
	if !ok {
		return globalRemarkCreatedResponse{}, deckGesture{}, false
	}
	var body deckRemarkBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return globalRemarkCreatedResponse{}, deckGesture{}, false
	}
	text := strings.TrimSpace(body.Body)
	if text == "" {
		text = strings.TrimSpace(body.Text)
	}
	return h.finishAddDeckRemark(w, r, path, text)
}

func (h *Handler) addUIDeckRemark(writer http.ResponseWriter, request *http.Request) (globalRemarkCreatedResponse, deckGesture, bool) {
	path, ok := h.parseDeckRemarkPath(writer, request)
	if !ok {
		return globalRemarkCreatedResponse{}, deckGesture{}, false
	}
	var body uiDeckRemarkBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return globalRemarkCreatedResponse{}, deckGesture{}, false
	}
	return h.finishAddDeckRemark(writer, request, path, strings.TrimSpace(body.Body))
}

func (h *Handler) finishAddDeckRemark(writer http.ResponseWriter, request *http.Request, path deckRemarkPath, text string) (globalRemarkCreatedResponse, deckGesture, bool) {
	var none globalRemarkCreatedResponse
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, deckID := path.threadID, path.deckID
	round, ok := h.readerRound(writer, request)
	if !ok {
		return none, deckGesture{}, false
	}
	res, err := h.deps.Content.AddDeckGlobalRemark(request.Context(), actor, deckID, threadID, text, round, h.deps.EnsureHumanAgent)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	at := res.At.Format(time.RFC3339Nano)
	return globalRemarkCreatedResponse{
		DocumentID: res.DeckID,
		Remark: globalRemarkResponse{
			ID:        res.RemarkID,
			Round:     res.Round,
			Body:      res.Body,
			By:        httpx.ActorIdentityToJSON(res.Author),
			Author:    httpx.ActorIdentityToJSON(res.Author),
			At:        at,
			CreatedAt: at,
		},
		Woken: res.Woken,
	}, deckGesture{threadID: threadID, deckID: res.DeckID, round: round}, true
}

func (h *Handler) handleAddBlockRemark(w http.ResponseWriter, r *http.Request) {
	if created, _, ok := h.addBlockRemark(w, r); ok {
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}

// blockRemarkPath is the thread and block a block remark is posted on.
type blockRemarkPath struct {
	threadID int64
	blockID  int64
}

// parseBlockRemarkPath reads the path before the body, as the public route always did.
func (h *Handler) parseBlockRemarkPath(writer http.ResponseWriter, request *http.Request) (blockRemarkPath, bool) {
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return blockRemarkPath{}, false
	}
	blockID, err := httpx.ParsePositiveID(request.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return blockRemarkPath{}, false
	}
	return blockRemarkPath{threadID: threadID, blockID: blockID}, true
}

func (h *Handler) addBlockRemark(w http.ResponseWriter, r *http.Request) (blockRemarkCreatedResponse, deckGesture, bool) {
	path, ok := h.parseBlockRemarkPath(w, r)
	if !ok {
		return blockRemarkCreatedResponse{}, deckGesture{}, false
	}
	var body blockRemarkBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return blockRemarkCreatedResponse{}, deckGesture{}, false
	}
	replyTo := body.ReplyTo
	if replyTo == nil && body.ReplyRef != nil {
		replyTo = body.ReplyRef
	}
	return h.finishAddBlockRemark(w, r, path, body.Body, body.Anchor, body.AnchorVersion, body.ReplyRef, replyTo)
}

func (h *Handler) addUIBlockRemark(writer http.ResponseWriter, request *http.Request) (blockRemarkCreatedResponse, deckGesture, bool) {
	path, ok := h.parseBlockRemarkPath(writer, request)
	if !ok {
		return blockRemarkCreatedResponse{}, deckGesture{}, false
	}
	var body uiBlockRemarkBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return blockRemarkCreatedResponse{}, deckGesture{}, false
	}
	return h.finishAddBlockRemark(writer, request, path, body.Body, body.Anchor, body.AnchorVersion, body.ReplyRef, body.ReplyRef)
}

func (h *Handler) finishAddBlockRemark(writer http.ResponseWriter, request *http.Request, path blockRemarkPath, bodyText string, rawAnchor json.RawMessage, anchorVersion *int, replyRef, replyTo *int64) (blockRemarkCreatedResponse, deckGesture, bool) {
	var none blockRemarkCreatedResponse
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, blockID := path.threadID, path.blockID
	var anchorBytes []byte
	if trimmed := bytes.TrimSpace(rawAnchor); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		anchorBytes = trimmed
	}
	if replyRef != nil && len(anchorBytes) > 0 {
		httpx.WriteError(writer, request, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Cannot provide both 'anchor' and 'reply_ref'.",
			"Omit 'anchor' when replying to an existing remark.",
			apiv3.FieldProblem{Name: "reply_ref", Problem: "mutually exclusive with anchor"},
		))
		return none, deckGesture{}, false
	}
	anchorResumed := false
	if replyTo != nil && len(anchorBytes) == 0 {
		anchorBytes, anchorVersion, anchorResumed = h.deps.Content.ResolveParentRemarkAnchor(request.Context(), actor, threadID, *replyTo, blockID, anchorVersion)
	}
	round, ok := h.readerRound(writer, request)
	if !ok {
		return none, deckGesture{}, false
	}
	rm, woken, err := h.deps.Content.AddBlockRemark(request.Context(), actor, threadID, blockID, contentapp.AddBlockRemarkInput{
		Body:          bodyText,
		Anchor:        anchorBytes,
		AnchorVersion: anchorVersion,
		ReplyTo:       replyTo,
		Round:         round,
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	resp := blockRemarkCreatedResponse{BlockID: blockID, Remark: remarkToJSON(rm), Woken: woken}
	if replyTo != nil {
		resp.RepliesTo = replyTo
		resp.AnchorResumed = &anchorResumed
	}
	return resp, deckGesture{threadID: threadID, deckID: rm.DeckID, round: round}, true
}

func (h *Handler) HandleResolveRemark(w http.ResponseWriter, r *http.Request) {
	h.handleRemarkResolution(w, r, true)
}

func (h *Handler) handleReopenRemark(w http.ResponseWriter, r *http.Request) {
	h.handleRemarkResolution(w, r, false)
}

func (h *Handler) handleRemarkResolution(w http.ResponseWriter, r *http.Request, resolve bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	remarkID, err := httpx.ParsePositiveID(r.PathValue("remark_id"), "remark_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rm, already, err := h.resolveRemark(r.Context(), actor, threadID, remarkID, resolve)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.MaskActorIdentitiesForViewer(r.Context(), h.deps.Reads, actor.UserID, &rm.Author)
	httpx.WriteJSON(w, http.StatusOK, remarkResolutionResponse{Remark: remarkToJSON(rm), Already: already})
}
