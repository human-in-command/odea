package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleListDeckRemarks(w http.ResponseWriter, r *http.Request) {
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
	deck, err := rt.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, true)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
	items, total, err := rt.loadDeckRemarkPage(r.Context(), actor, threadID, deck.ID, afterID, limit)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
		resp.Refs = rt.reads().ResolveTextRefs(r.Context(), actor, refTexts...)
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// loadDeckRemarkPage reads one page of the remarks of a deck, in id order, from the
// threads the actor can read. It returns the page, which holds one more row than
// the limit when there is a next page, and the total number of remarks readable.
func (rt *Router) loadDeckRemarkPage(ctx context.Context, actor domain.Actor, threadID, deckID, afterID int64, limit int) ([]deckRemarkItem, int, error) {
	rows, total, err := rt.deps.Content.LoadDeckRemarkPage(ctx, actor, threadID, deckID, afterID, limit)
	if err != nil {
		return nil, 0, err
	}
	items := make([]deckRemarkItem, 0, len(rows))
	for _, row := range rows {
		rm := row.Remark
		anchor, anchorState := deckRemarkAnchor(rm.Anchor, rm.AnchorVersion, row.BlockVersion)
		rt.maskActorIdentitiesForViewer(ctx, actor.UserID, &rm.Author)
		items = append(items, deckRemarkItem{
			ID:            rm.ID,
			Block:         rm.BlockID,
			BlockID:       rm.BlockID,
			ThreadID:      rm.ThreadID,
			Body:          rm.Body,
			Author:        actorIdentityToJSON(rm.Author),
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

func (rt *Router) handleAddDeckRemark(w http.ResponseWriter, r *http.Request) {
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
		Body string `json:"body"`
		Text string `json:"text"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	text := strings.TrimSpace(body.Body)
	if text == "" {
		text = strings.TrimSpace(body.Text)
	}
	if text == "" || utf8.RuneCountInString(text) > domain.RemarkBodyMaxLen {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Remark body must be 1..200,000 characters.", "Provide a non-empty remark body."))
		return
	}
	deck, err := rt.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	deckID = deck.ID
	if deck.ArchivedAt != nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Conflict(apiv3.CodeDocumentArchived, "Cannot remark on an archived document.", "Restore the document first."))
		return
	}
	var (
		byAgent   int64
		bySession *int64
	)
	switch actor.Kind {
	case domain.ActorOperator:
		agentID, _, err := rt.ensureHumanAgent(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		byAgent = agentID
	case domain.ActorSession:
		byAgent = actor.AgentID
		sid := actor.SessionID
		bySession = &sid
	default:
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(apiv3.CodeAccessDenied, "Only a session or human operator can post a deck remark.", "Authenticate with a session or UI cookie."))
		return
	}

	res, err := rt.deps.Content.AddDeckGlobalRemark(r.Context(), deckID, threadID, text, byAgent, bySession)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	at := res.At.Format(time.RFC3339Nano)
	httpx.WriteJSON(w, http.StatusCreated, globalRemarkCreatedResponse{
		DocumentID: deckID,
		Remark: globalRemarkResponse{
			ID:        res.RemarkID,
			Round:     res.Round,
			Body:      res.Body,
			By:        actorIdentityToJSON(res.Author),
			Author:    actorIdentityToJSON(res.Author),
			At:        at,
			CreatedAt: at,
		},
		Woken: rt.warnDeckOwnerOfRemark(r.Context(), actor, threadID, deck),
	})
}

// warnDeckOwnerOfRemark wakes the deck's owner about a global remark and returns
// the woken names, [] when none. A human annotating a human-targeted deck wakes
// nobody mid-review: the agent is woken once on final feedback.
func (rt *Router) warnDeckOwnerOfRemark(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) []string {
	woken := []string{}
	if actor.Kind == domain.ActorOperator && strings.EqualFold(strings.TrimSpace(deck.Audience), "human") {
		return woken
	}
	name, err := rt.deps.Content.WarnAgent(ctx, actor, threadID, deck.OwnerAgent, deck.CreatedSession, func(who, subject string) string {
		return domain.LineDeckRemark(who, deck.ID, threadID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken
}

func (rt *Router) handleAddBlockRemark(w http.ResponseWriter, r *http.Request) {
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
		Body          string          `json:"body"`
		Anchor        json.RawMessage `json:"anchor"`
		AnchorVersion *int            `json:"anchor_version"`
		ReplyTo       *int64          `json:"reply_to"`
		ReplyRef      *int64          `json:"reply_ref"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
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
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Cannot provide both 'anchor' and 'reply_ref'.",
			"Omit 'anchor' when replying to an existing remark.",
			apiv3.FieldProblem{Name: "reply_ref", Problem: "mutually exclusive with anchor"},
		))
		return
	}
	anchorVersion := body.AnchorVersion
	anchorResumed := false
	if replyTo != nil && len(anchorBytes) == 0 {
		anchorBytes, anchorVersion, anchorResumed = rt.deps.Content.ResolveParentRemarkAnchor(r.Context(), actor, threadID, *replyTo, blockID, anchorVersion)
	}
	rm, err := rt.deps.Content.AddBlockRemark(r.Context(), actor, threadID, blockID, app.AddBlockRemarkInput{
		Body:          body.Body,
		Anchor:        anchorBytes,
		AnchorVersion: anchorVersion,
		ReplyTo:       replyTo,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	woken := []string{}
	if !rt.isHumanReviewingHumanDeck(r.Context(), actor, threadID, blockID) {
		woken = rt.warnBlockAuthor(r.Context(), actor, threadID, blockID, func(who string, bid int64, subject string) string {
			return domain.LineBlockRemark(who, bid, threadID, subject)
		})
	}
	resp := blockRemarkCreatedResponse{BlockID: blockID, Remark: remarkToJSON(rm), Woken: woken}
	if replyTo != nil {
		resp.RepliesTo = replyTo
		resp.AnchorResumed = &anchorResumed
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

func (rt *Router) loadOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanIDs []int64, sinceRemID *int64) ([]domain.BlockRemark, error) {
	return rt.deps.Content.LoadOpenHumanDeckRemarks(ctx, deckID, threadID, humanIDs, sinceRemID)
}

func (rt *Router) handleResolveRemark(w http.ResponseWriter, r *http.Request) {
	rt.handleRemarkResolution(w, r, true)
}

func (rt *Router) handleReopenRemark(w http.ResponseWriter, r *http.Request) {
	rt.handleRemarkResolution(w, r, false)
}

func (rt *Router) handleRemarkResolution(w http.ResponseWriter, r *http.Request, resolve bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	remarkID, err := httpx.ParsePositiveID(r.PathValue("remark_id"), "remark_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	rm, already, err := rt.resolveRemark(r.Context(), actor, threadID, remarkID, resolve)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	rt.maskActorIdentitiesForViewer(r.Context(), actor.UserID, &rm.Author)
	httpx.WriteJSON(w, http.StatusOK, remarkResolutionResponse{Remark: remarkToJSON(rm), Already: already})
}
