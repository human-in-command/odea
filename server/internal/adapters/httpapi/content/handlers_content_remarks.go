package content

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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

func (h *Handler) addDeckRemark(w http.ResponseWriter, r *http.Request) (globalRemarkCreatedResponse, deckGesture, bool) {
	var none globalRemarkCreatedResponse
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	var body deckRemarkBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	text := strings.TrimSpace(body.Body)
	if text == "" {
		text = strings.TrimSpace(body.Text)
	}
	if text == "" || utf8.RuneCountInString(text) > domain.RemarkBodyMaxLen {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Remark body must be 1..200,000 characters.", "Provide a non-empty remark body."))
		return none, deckGesture{}, false
	}
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	deckID = deck.ID
	if deck.ArchivedAt != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict(apiv3.CodeDocumentArchived, "Cannot remark on an archived document.", "Restore the document first."))
		return none, deckGesture{}, false
	}
	var (
		byAgent   int64
		bySession *int64
	)
	switch actor.Kind {
	case domain.ActorOperator:
		agentID, _, err := h.deps.EnsureHumanAgent(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return none, deckGesture{}, false
		}
		byAgent = agentID
	case domain.ActorSession:
		byAgent = actor.AgentID
		sid := actor.SessionID
		bySession = &sid
	default:
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(apiv3.CodeAccessDenied, "Only a session or human operator can post a deck remark.", "Authenticate with a session or UI cookie."))
		return none, deckGesture{}, false
	}

	round, ok := h.readerRound(w, r)
	if !ok {
		return none, deckGesture{}, false
	}
	res, err := h.deps.Content.AddDeckGlobalRemark(r.Context(), deckID, threadID, text, byAgent, bySession, round)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	at := res.At.Format(time.RFC3339Nano)
	return globalRemarkCreatedResponse{
		DocumentID: deckID,
		Remark: globalRemarkResponse{
			ID:        res.RemarkID,
			Round:     res.Round,
			Body:      res.Body,
			By:        httpx.ActorIdentityToJSON(res.Author),
			Author:    httpx.ActorIdentityToJSON(res.Author),
			At:        at,
			CreatedAt: at,
		},
		Woken: h.warnDeckOwnerOfRemark(r.Context(), actor, threadID, deck),
	}, deckGesture{threadID: threadID, deckID: deckID, round: round}, true
}

// warnDeckOwnerOfRemark wakes the deck's owner about a global remark and returns
// the woken names, [] when none. A human annotating a human-targeted deck wakes
// nobody mid-review: the agent is woken once on final feedback.
func (h *Handler) warnDeckOwnerOfRemark(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) []string {
	woken := []string{}
	if actor.Kind == domain.ActorOperator && strings.EqualFold(strings.TrimSpace(deck.Audience), "human") {
		return woken
	}
	name, err := h.deps.Content.WarnAgent(ctx, actor, threadID, deck.OwnerAgent, deck.CreatedSession, func(who, subject string) string {
		return domain.LineDeckRemark(who, deck.ID, threadID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken
}

func (h *Handler) handleAddBlockRemark(w http.ResponseWriter, r *http.Request) {
	if created, _, ok := h.addBlockRemark(w, r); ok {
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}

func (h *Handler) addBlockRemark(w http.ResponseWriter, r *http.Request) (blockRemarkCreatedResponse, deckGesture, bool) {
	var none blockRemarkCreatedResponse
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
	var body blockRemarkBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	var anchorBytes []byte
	if trimmed := bytes.TrimSpace(body.Anchor); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		anchorBytes = trimmed
	}
	replyTo := body.ReplyTo
	if replyTo == nil && body.ReplyRef != nil {
		replyTo = body.ReplyRef
	}
	if body.ReplyRef != nil && len(anchorBytes) > 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Cannot provide both 'anchor' and 'reply_ref'.",
			"Omit 'anchor' when replying to an existing remark.",
			apiv3.FieldProblem{Name: "reply_ref", Problem: "mutually exclusive with anchor"},
		))
		return none, deckGesture{}, false
	}
	anchorVersion := body.AnchorVersion
	anchorResumed := false
	if replyTo != nil && len(anchorBytes) == 0 {
		anchorBytes, anchorVersion, anchorResumed = h.deps.Content.ResolveParentRemarkAnchor(r.Context(), actor, threadID, *replyTo, blockID, anchorVersion)
	}
	// Read before the write: a failed read refuses it, with nothing done.
	reviewing, err := h.isHumanReviewingHumanDeck(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	round, ok := h.readerRound(w, r)
	if !ok {
		return none, deckGesture{}, false
	}
	rm, err := h.deps.Content.AddBlockRemark(r.Context(), actor, threadID, blockID, contentapp.AddBlockRemarkInput{
		Body:          body.Body,
		Anchor:        anchorBytes,
		AnchorVersion: anchorVersion,
		ReplyTo:       replyTo,
		Round:         round,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, deckGesture{}, false
	}
	woken := []string{}
	if !reviewing {
		woken = h.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockRemark(who, bid, threadID, subject)
		})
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
