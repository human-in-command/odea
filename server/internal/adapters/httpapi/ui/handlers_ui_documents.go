package ui

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

// LoadHumanSelfAgentIDs returns the set of human-self agent IDs owned by userID.
func (h *Handler) LoadHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	if h.deps.Content == nil {
		return map[int64]struct{}{}, nil
	}
	return h.deps.Content.ListHumanSelfAgentIDs(ctx, userID)
}

func (h *Handler) applyForeignDeckAuthors(ctx context.Context, userID int64, raw []httpx.DeckInboxQueryRow) []DeckInboxRow {
	type foreignDeckOwner struct {
		idx       int
		agentID   int64
		agentType string
		ownerName string
	}
	var foreignDecks []foreignDeckOwner
	var foreignDeckAgentIDs []int64
	deckRows := make([]DeckInboxRow, 0, len(raw))
	for i, r := range raw {
		deckRows = append(deckRows, deckInboxRowFromPort(r))
		if r.OwnerAgent > 0 && httpx.IsForeignOwner(userID, r.OwnerUserID) && !domain.IsHumanAgentType(r.OwnerAgentType) && !domain.IsGuestAgentType(r.OwnerAgentType) {
			foreignDecks = append(foreignDecks, foreignDeckOwner{
				idx:       i,
				agentID:   r.OwnerAgent,
				agentType: r.OwnerAgentType,
				ownerName: r.OwnerDisplayName,
			})
			foreignDeckAgentIDs = append(foreignDeckAgentIDs, r.OwnerAgent)
		}
	}
	if len(foreignDecks) > 0 {
		pubNames := h.reads().ResolvePublicAgentNames(ctx, foreignDeckAgentIDs, nil)
		for _, fd := range foreignDecks {
			if pn, ok := pubNames[fd.agentID]; ok {
				deckRows[fd.idx].Author = pn.Name
			} else {
				deckRows[fd.idx].Author = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: fd.ownerName,
					AgentType:        fd.agentType,
				}).Name
			}
		}
	}
	return deckRows
}

func assembleDeckInboxItems(
	deckRows []DeckInboxRow,
	toReviewByDeck map[int64]int,
	newsByDeck map[int64]DeckNews,
	attachedByDeck map[int64][]domain.DeckThreadLink,
) []DeckInboxItem {
	items := make([]DeckInboxItem, 0, len(deckRows))
	for _, r := range deckRows {
		news := newsByDeck[r.ID]
		if r.DeckState == "draft" {
			// the round being revised is not news until its author marks it ready (#130)
			news = DeckNews{}
		}
		items = append(items, DeckInboxItem{
			row:             r,
			toReview:        toReviewByDeck[r.ID],
			news:            news,
			activityAt:      computeDeckActivityAt(r.CreatedAt, r.BlockUpdatedAt, r.RemarkAt),
			attachedThreads: attachedByDeck[r.ID],
		})
	}
	return items
}

// LoadDeckInboxItems loads and assembles deck inbox items for userID.
func (h *Handler) LoadDeckInboxItems(
	ctx context.Context,
	userID int64,
	now time.Time,
	threadID *int64,
	onlyIDs []int64,
	scope domain.DeckInboxScope,
) ([]DeckInboxItem, error) {
	if h.deps.Content == nil {
		return nil, nil
	}
	rawRows, err := h.deps.Content.ListDeckInboxRows(ctx, userID, threadID, onlyIDs, scope)
	if err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, nil
	}
	selfIDs, err := h.LoadHumanSelfAgentIDs(ctx, userID)
	if err != nil {
		return nil, err
	}

	deckRows := h.applyForeignDeckAuthors(ctx, userID, rawRows)
	deckIDs := make([]int64, 0, len(deckRows))
	for _, r := range deckRows {
		deckIDs = append(deckIDs, r.ID)
	}

	toReviewByDeck := make(map[int64]int, len(deckRows))
	drafted, read, err := h.listAsRead(ctx, deckRows, toReviewByDeck)
	if err != nil {
		return nil, err
	}
	remainingToReviewIDs := make([]int64, 0, len(deckRows))
	for _, r := range deckRows {
		if _, ok := read[r.ID]; !ok && !domain.DeckHiddenAsDraft(r.DeckState, r.Round) {
			remainingToReviewIDs = append(remainingToReviewIDs, r.ID)
		}
	}
	if len(remainingToReviewIDs) > 0 {
		loadedToReview, err := h.deps.Content.LoadDeckToReviewCounts(ctx, remainingToReviewIDs)
		if err != nil {
			return nil, err
		}
		for id, count := range loadedToReview {
			toReviewByDeck[id] = count
		}
	}
	newsByDeck, err := h.LoadDeckNewsBulk(ctx, userID, deckIDs, selfIDs)
	if err != nil {
		return nil, err
	}
	attachedByDeck, err := h.loadDeckAttachedThreadsBulk(ctx, userID, deckIDs)
	if err != nil {
		return nil, err
	}
	items := assembleDeckInboxItems(deckRows, toReviewByDeck, newsByDeck, attachedByDeck)
	// One bulk read for all the decks, never one per deck.
	readings, err := h.loadDeckReadingsBulk(ctx, items, read, now)
	if err != nil {
		return nil, err
	}
	for i := range items {
		reading := readings[items[i].row.ID]
		wait := reading.Wait
		items[i].reader = reading.Reader
		items[i].preparation = reading.Preparation
		row := items[i].row
		items[i].resuming = items[i].filed() && row.WaitingAgent && row.ArchivedAt == nil && row.ThreadState == "open"
		items[i].turn, items[i].decisions = wait.Turn, wait.Decisions
		if wait.ToReview != nil {
			items[i].toReview = *wait.ToReview
		}
		if p, ok := drafted[items[i].row.ID]; ok {
			items[i].preview = &p
		}
	}
	return items, nil
}

// loadDeckReadingsBulk reads all the decks at once.
func (h *Handler) loadDeckReadingsBulk(ctx context.Context, items []DeckInboxItem, read map[int64]domain.Deck, now time.Time) (map[int64]domain.DeckReading, error) {
	inputs := make([]domain.DeckReadingInput, 0, len(items))
	for _, it := range items {
		row := it.row
		inputs = append(inputs, domain.DeckReadingInput{
			Deck: domain.Deck{
				ID: row.ID, ThreadID: row.ThreadID, State: row.DeckState, Round: row.Round,
				Audience: row.Audience, ArchivedAt: row.ArchivedAt,
				OwnerAgent: row.OwnerAgent, Owner: domain.ActorIdentity{AgentID: row.OwnerAgent, AgentType: row.OwnerAgentType},
			},
			Reader: it.readerInput(),
		})
	}
	return h.deps.Content.DeckReadings(ctx, inputs, read, now)
}

func (h *Handler) loadDeckAttachedThreadsBulk(ctx context.Context, userID int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error) {
	if h.deps.Content == nil || len(deckIDs) == 0 {
		return make(map[int64][]domain.DeckThreadLink), nil
	}
	return h.deps.Content.ListVisibleDeckThreadsBulk(ctx, userID, deckIDs)
}

// LoadDeckNewsBulk loads unread deck news counters for deckIDs.
func (h *Handler) LoadDeckNewsBulk(
	ctx context.Context,
	userID int64,
	deckIDs []int64,
	selfIDs map[int64]struct{},
) (map[int64]DeckNews, error) {
	out := make(map[int64]DeckNews, len(deckIDs))
	if h.deps.Content == nil || len(deckIDs) == 0 {
		return out, nil
	}
	raw, err := h.deps.Content.LoadDeckNewsBulk(ctx, userID, deckIDs, selfIDs)
	if err != nil {
		return nil, err
	}
	for deckID, n := range raw {
		out[deckID] = DeckNews{
			Added:    n.Added,
			Modified: n.Modified,
			Remarks:  n.Remarks,
			Replies:  n.Replies,
		}
	}
	return out, nil
}

type listDocumentsQuery struct {
	view         string
	offset       int
	limit        int
	threadFilter *int64
	contextMode  string
	toDecide     bool
	modified     bool
	yesterday    bool
}

func (h *Handler) parseUIListDocumentsQuery(r *http.Request) (listDocumentsQuery, error) {
	q := r.URL.Query()
	view := strings.TrimSpace(q.Get("view"))
	if !isValidDeckInboxView(view) {
		return listDocumentsQuery{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("view: unknown %q", view),
			"Use one of: for_me, to_decide, notes, filed, archived, all, or omit view.",
		)
	}
	offset, err := parseOffsetCursor(q.Get("after"))
	if err != nil {
		return listDocumentsQuery{}, err
	}
	limit := httpx.QueryInt(r, "limit", 50)
	if limit <= 0 {
		limit = 50
	}
	if limit > DeckBatchIDsMax {
		limit = DeckBatchIDsMax
	}
	var threadFilter *int64
	if rawTID := strings.TrimSpace(q.Get("thread_id")); rawTID != "" {
		tid, err := httpx.ParsePositiveID(rawTID, "thread_id")
		if err != nil {
			return listDocumentsQuery{}, err
		}
		threadFilter = &tid
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		return listDocumentsQuery{}, err
	}
	return listDocumentsQuery{
		view:         view,
		offset:       offset,
		limit:        limit,
		threadFilter: threadFilter,
		contextMode:  contextMode,
		toDecide:     httpx.QueryBool(r, "to_decide"),
		modified:     httpx.QueryBool(r, "modified"),
		yesterday:    httpx.QueryBool(r, "yesterday"),
	}, nil
}

func (h *Handler) filterDeckItemsByContext(
	ctx context.Context,
	userID int64,
	allItems []DeckInboxItem,
	contextMode string,
	threadFilter *int64,
	unread *uiapp.UnreadParts,
) ([]DeckInboxItem, map[int64]httpx.ThreadContext) {
	// The work/personal context filter: a document carries the derived context of its thread
	// and leaves the list, its counts and its total when that context is the other one. A read
	// limited to one thread (`thread_id`, the documents panel of an open thread) is not a list:
	// the filter does not apply to it.
	if contextMode == domain.SpaceKeyAll || threadFilter != nil || len(allItems) == 0 {
		return allItems, nil
	}
	threadIDs := make([]int64, 0, len(allItems))
	seen := make(map[int64]bool, len(allItems))
	for _, it := range allItems {
		if !seen[it.row.ThreadID] {
			seen[it.row.ThreadID] = true
			threadIDs = append(threadIDs, it.row.ThreadID)
		}
	}
	contexts := h.reads().LoadThreadContexts(ctx, userID, threadIDs)
	// Every thread the filter reads names the parts it could not read, kept or hidden:
	// a failed read hides its documents under a space filter instead of passing them off
	// as absent from that space.
	for _, it := range allItems {
		unread.Add(contexts[it.row.ThreadID].Unread...)
	}
	kept := allItems[:0]
	for _, it := range allItems {
		if domain.SpaceSetVisible(contexts[it.row.ThreadID].Spaces, contextMode) {
			kept = append(kept, it)
		}
	}
	return kept, contexts
}

type DeckInboxPageJSON struct {
	Items      []DeckInboxItemJSON `json:"items"`
	Total      int                 `json:"total"`
	HasMore    bool                `json:"has_more"`
	NextCursor *string             `json:"next_cursor"`
	// Unread names the parts of the document threads' contexts that could not be read: an
	// unreadable one hides its documents under a space filter instead of passing them off as
	// absent from that space. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
	Counts deckViewCountsJSON `json:"counts"`
}

func (h *Handler) renderDeckInboxPage(
	ctx context.Context,
	userID int64,
	allItems []DeckInboxItem,
	contexts map[int64]httpx.ThreadContext,
	params listDocumentsQuery,
	now time.Time,
	unread *uiapp.UnreadParts,
) (DeckInboxPageJSON, error) {
	counts := countDeckViews(allItems)
	filtered := make([]DeckInboxItem, 0, len(allItems))
	for _, it := range allItems {
		if keepDeckView(it, params.view) && keepDeckFilters(it, now, params.toDecide, params.modified, params.yesterday, h.deps.Location) {
			filtered = append(filtered, it)
		}
	}
	sortDeckInboxItems(filtered)
	if params.view == "for_me" {
		toAnswerFirst(filtered)
	}

	total := len(filtered)
	start := min(params.offset, total)
	end := min(start+params.limit, total)
	pageSlice := filtered[start:end]
	hasMore := end < total
	var nextCursor *string
	if hasMore {
		c := fmt.Sprintf("o%d", end)
		nextCursor = &c
	}

	pageDeckIDs := make([]int64, 0, len(pageSlice))
	for _, it := range pageSlice {
		if it.preview == nil {
			pageDeckIDs = append(pageDeckIDs, it.row.ID)
		}
	}
	var previewsByDeck map[int64]httpx.DeckPreview
	if len(pageDeckIDs) > 0 {
		var err error
		previewsByDeck, err = h.deps.Content.LoadDeckPreviewsBulk(ctx, pageDeckIDs)
		if err != nil {
			return DeckInboxPageJSON{}, err
		}
	}

	if contexts == nil && len(pageSlice) > 0 {
		pageThreadIDs := make([]int64, 0, len(pageSlice))
		seenThreads := make(map[int64]bool, len(pageSlice))
		for _, it := range pageSlice {
			if !seenThreads[it.row.ThreadID] {
				seenThreads[it.row.ThreadID] = true
				pageThreadIDs = append(pageThreadIDs, it.row.ThreadID)
			}
		}
		contexts = h.reads().LoadThreadContexts(ctx, userID, pageThreadIDs)
	}
	// Name the parts of the page's thread contexts that could not be read, whether the
	// contexts came from the context filter or were loaded here for the page.
	for _, it := range pageSlice {
		unread.Add(contexts[it.row.ThreadID].Unread...)
	}

	outItems := make([]DeckInboxItemJSON, 0, len(pageSlice))
	for _, it := range pageSlice {
		m := it.listedJSON()
		applyDeckPreviewToItemJSON(&m, it.previewOr(previewsByDeck[it.row.ID]))
		projects := contexts[it.row.ThreadID].Projects
		if projects == nil {
			projects = []string{}
		}
		spaces := httpx.NonNilStrings(contexts[it.row.ThreadID].Spaces.Keys)
		m.Spaces = &spaces
		allSpaces := contexts[it.row.ThreadID].Spaces.AllSpaces
		m.AllSpaces = &allSpaces
		m.ContextProjects = &projects
		outItems = append(outItems, m)
	}

	return DeckInboxPageJSON{
		Items:      outItems,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
		Counts:     counts.toJSON(),
		Unread:     unread.List(),
	}, nil
}

// HandleUIListDocumentsParity serves GET /api/v3/ui/documents.
func (h *Handler) HandleUIListDocumentsParity(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(reqcache.WithSessionExtras(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context()))))
	r = r.WithContext(ctx)
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	params, err := h.parseUIListDocumentsQuery(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Content == nil {
		httpx.WriteJSON(w, http.StatusOK, DeckInboxPageJSON{
			Items:      []DeckInboxItemJSON{},
			Total:      0,
			HasMore:    false,
			NextCursor: nil,
			Counts:     (deckViewCounts{}).toJSON(),
		})
		return
	}

	now := h.deps.Clock.Now().UTC()
	allItems, err := h.LoadDeckInboxItems(r.Context(), actor.UserID, now, params.threadFilter, nil, domain.DeckInboxScopeAll)
	timer.Mark("load_items")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	filteredByContext, contexts := h.filterDeckItemsByContext(r.Context(), actor.UserID, allItems, params.contextMode, params.threadFilter, unread)
	timer.Mark("filter_context")
	payload, err := h.renderDeckInboxPage(r.Context(), actor.UserID, filteredByContext, contexts, params, now, unread)
	timer.Mark("render_page")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	timer.Describe(
		"view", params.view,
		"limit", params.limit,
		"context_mode", params.contextMode,
		"items", len(allItems),
		"filtered", len(filteredByContext),
		"page_items", len(payload.Items),
	)
	httpx.WriteJSON(w, http.StatusOK, payload)
	timer.Mark("write_json")
}

// forYouDocumentsMax and forYouDecksMax bound the number of deck items surfaced in For You.
const (
	forYouDocumentsMax = 20
	forYouDecksMax     = 50
)

func selectForYouDeckItems(items []DeckInboxItem) ([]DeckInboxItem, []DeckInboxItem) {
	var docItems, deckItems []DeckInboxItem
	for _, it := range items {
		if it.row.ArchivedAt != nil || it.row.Audience != "human" || it.inPreparation() {
			continue
		}
		if it.filed() {
			continue
		}
		// A deck that waits for the human stays until the answer is sent, even with every
		// choice already set. It leaves the pile while all its threads are closed.
		if it.asksHuman() || it.row.Nature == "decide" {
			waits := domain.DeckShownInForYou(it.reader.State, domain.DeckState(it.row.DeckState), it.unreadVersion())
			if waits && !it.allThreadsClosed() && len(deckItems) < forYouDecksMax {
				deckItems = append(deckItems, it)
			}
			continue
		}
		if it.row.DeckState == "reviewed" {
			continue
		}
		if (it.reader.Inbox == domain.ForYouItemStateNew || it.reader.Inbox == domain.ForYouItemStateModified) && len(docItems) < forYouDocumentsMax {
			docItems = append(docItems, it)
		}
	}
	return docItems, deckItems
}

func marshalForYouDeckItems(items []DeckInboxItem, previews map[int64]httpx.DeckPreview) []DeckInboxItemJSON {
	out := make([]DeckInboxItemJSON, 0, len(items))
	for _, it := range items {
		m := it.listedJSON()
		applyDeckPreviewToItemJSON(&m, it.previewOr(previews[it.row.ID]))
		out = append(out, m)
	}
	return out
}

// loadForYouDocumentsAndDecks routes the For You documents and decks through the
// deck inbox so read markers, filing, re-entry on ready and draft exclusion
// behave exactly like the documents inbox.
func (h *Handler) loadForYouDocumentsAndDecks(ctx context.Context, userID int64, now time.Time) ([]DeckInboxItemJSON, []DeckInboxItemJSON) {
	if h.deps.Content == nil {
		return make([]DeckInboxItemJSON, 0), make([]DeckInboxItemJSON, 0)
	}
	ctx = reqcache.WithDeckInbox(ctx)
	items, err := h.LoadDeckInboxItems(ctx, userID, now, nil, nil, domain.DeckInboxScopeForYou)
	if err != nil || len(items) == 0 {
		return make([]DeckInboxItemJSON, 0), make([]DeckInboxItemJSON, 0)
	}
	sortDeckInboxItems(items)
	docItems, deckItems := selectForYouDeckItems(items)

	ids := make([]int64, 0, len(docItems)+len(deckItems))
	for _, it := range docItems {
		ids = append(ids, it.row.ID)
	}
	for _, it := range deckItems {
		ids = append(ids, it.row.ID)
	}
	previews := map[int64]httpx.DeckPreview{}
	if len(ids) > 0 {
		if p, perr := h.deps.Content.LoadDeckPreviewsBulk(ctx, ids); perr == nil { // best effort: the cards are served without previews
			previews = p
		}
	}
	return marshalForYouDeckItems(docItems, previews), marshalForYouDeckItems(deckItems, previews)
}
