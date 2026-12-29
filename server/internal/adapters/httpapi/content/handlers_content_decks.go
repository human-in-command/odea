package content

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

func (h *Handler) handleCreateDeck(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body openBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if (body.Nature != "" && body.Nature != "read") || len(body.Choices) > 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidChoices,
			"Choices belong to each panel, no longer to the whole deck.",
			fmt.Sprintf("Update the connector, then put the choices on the panels: odea doc add %d <n> --file a.png --choices \"Keep|Redo*\".", threadID),
			apiv3.FieldProblem{Name: "choices", Problem: "set them on each panel"},
		))
		return
	}
	deck, err := h.deps.Content.CreateDeck(r.Context(), actor, threadID, contentapp.CreateDeckInput{
		Title:    body.Title,
		Audience: body.Audience,
		State:    body.State,
		Pinned:   body.Pinned,
		Question: body.Question,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out, err := h.deckResponse(r.Context(), actor, threadID, deck, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, deckWrittenResponse{DeckResponse: out, HumanSeesChangeNow: h.humanSeesDeckChangeNow(r.Context(), actor, threadID, deck), Warnings: domain.DeckWarnings(deck)})
}

func DecodeDeckChoices(raw []json.RawMessage) ([]domain.DeckChoice, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]domain.DeckChoice, 0, len(raw))
	for i, item := range raw {
		trimmed := bytes.TrimSpace(item)
		if len(trimmed) == 0 {
			continue
		}
		if trimmed[0] == '"' {
			var label string
			if err := json.Unmarshal(trimmed, &label); err != nil {
				return nil, domain.InvalidInput(
					apiv3.CodeInvalidChoices,
					fmt.Sprintf("Choice #%d is not a valid string.", i+1),
					"Provide string labels or choice objects in 'choices'.",
					apiv3.FieldProblem{Name: "choices", Problem: "invalid choice entry"},
				)
			}
			label = strings.TrimSpace(label)
			resume := false
			if strings.HasSuffix(label, "*") {
				resume = true
				label = strings.TrimSpace(strings.TrimSuffix(label, "*"))
			}
			out = append(out, domain.DeckChoice{
				Label:  label,
				Resume: resume,
			})
			continue
		}
		var choice domain.DeckChoice
		if err := json.Unmarshal(trimmed, &choice); err != nil {
			return nil, domain.InvalidInput(
				apiv3.CodeInvalidChoices,
				fmt.Sprintf("Choice #%d is not a valid choice object or string.", i+1),
				"Provide string labels or {key, label, resume} objects in 'choices'.",
				apiv3.FieldProblem{Name: "choices", Problem: "invalid choice entry"},
			)
		}
		out = append(out, choice)
	}
	return out, nil
}

func (h *Handler) lookupDeckHumanState(ctx context.Context, userID, deckID int64, humanName string) deckHumanState {
	state := defaultDeckHumanState(humanName)
	if !h.deps.DBReady || userID <= 0 {
		return state
	}
	read, found, err := h.deps.Content.DeckReadState(ctx, userID, deckID)
	if err != nil || !found {
		return state
	}
	return deckHumanStateFromRead(humanName, read)
}

type deckBlockStats struct {
	blockCount int
	toReview   int
	versionMax int
	maxUpdated *time.Time
}

func (h *Handler) loadDeckBlockStatsBulk(ctx context.Context, deckIDs []int64) (map[int64]deckBlockStats, error) {
	out := make(map[int64]deckBlockStats, len(deckIDs))
	if !h.deps.DBReady || len(deckIDs) == 0 {
		return out, nil
	}
	toReview, err := LoadDeckToReviewCounts(ctx, h.deps.Content, deckIDs)
	if err != nil {
		return nil, err
	}
	stats, err := h.deps.Content.DeckBlockStats(ctx, deckIDs)
	if err != nil {
		return nil, err
	}
	for deckID, st := range stats {
		out[deckID] = deckBlockStats{
			blockCount: st.BlockCount,
			toReview:   toReview[deckID],
			versionMax: st.VersionMax,
			maxUpdated: st.MaxUpdated,
		}
	}
	return out, nil
}

func (h *Handler) loadDeckRemarkCountsBulk(ctx context.Context, deckIDs []int64) (map[int64]int, error) {
	if !h.deps.DBReady || len(deckIDs) == 0 {
		return make(map[int64]int, len(deckIDs)), nil
	}
	return h.deps.Content.DeckRemarkCounts(ctx, deckIDs)
}

func defaultDeckHumanState(humanName string) deckHumanState {
	return deckHumanState{Human: httpx.OptionalString(humanName), State: "new"}
}

// deckHumanStateFromRead fills the human state of one deck from its stored read
// row: as soon as the row exists the comment is a string, empty when the human
// wrote nothing.
func deckHumanStateFromRead(humanName string, read contentports.DeckReadState) deckHumanState {
	state := defaultDeckHumanState(humanName)
	state.OpenedAt = httpx.OptionalTimeString(read.OpenedAt)
	state.FiledAt = httpx.OptionalTimeString(read.FiledAt)
	state.Comment = deckHumanComment(read.Comment)
	if read.FiledAt != nil {
		state.State = "filed"
	} else if read.OpenedAt != nil {
		state.State = "open"
	}
	return state
}

// deckHumanComment keeps the answer of a read row a string, empty when the human
// wrote no comment; only the absence of a row leaves the comment null.
func deckHumanComment(filedComment *string) *string {
	comment := ""
	if filedComment != nil {
		comment = *filedComment
	}
	return &comment
}

func (h *Handler) lookupDeckHumanStatesBulk(ctx context.Context, userID int64, deckIDs []int64, humanName string) (map[int64]deckHumanState, error) {
	out := make(map[int64]deckHumanState, len(deckIDs))
	if !h.deps.DBReady || userID <= 0 || len(deckIDs) == 0 {
		return out, nil
	}
	reads, err := h.deps.Content.DeckReadStates(ctx, userID, deckIDs)
	if err != nil {
		return nil, err
	}
	for deckID, read := range reads {
		out[deckID] = deckHumanStateFromRead(humanName, read)
	}
	return out, nil
}

func (h *Handler) handleListDecks(w http.ResponseWriter, r *http.Request) {
	if list, ok := h.listDecks(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, list)
	}
}

func (h *Handler) listDecks(w http.ResponseWriter, r *http.Request) (deckListResponse, bool) {
	var none deckListResponse
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	includeArchived := httpx.QueryBool(r, "archived")
	limit := httpx.QueryInt(r, "limit", apiv3.PageLimitDefault)
	list, err := h.deps.Content.ListDecks(r.Context(), actor, threadID, includeArchived, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	includeDrafts := !strings.HasPrefix(r.URL.Path, "/api/v3/ui/") || httpx.QueryBool(r, "drafts")
	if !includeDrafts {
		filtered := make([]domain.Deck, 0, len(list))
		for _, dk := range list {
			if domain.DeckHiddenAsDraft(dk.State, dk.Round) {
				continue
			}
			filtered = append(filtered, dk)
		}
		list = filtered
	}
	humanName := h.deps.LookupHumanDisplayName(r.Context(), actor.UserID)
	deckIDs := make([]int64, 0, len(list))
	for _, dk := range list {
		deckIDs = append(deckIDs, dk.ID)
	}
	previewsByDeck, err := LoadDeckPreviewsBulk(r.Context(), h.deps.Content, deckIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	blockStatsByDeck, err := h.loadDeckBlockStatsBulk(r.Context(), deckIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	remarkCountsByDeck, err := h.loadDeckRemarkCountsBulk(r.Context(), deckIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	humanStatesByDeck, err := h.lookupDeckHumanStatesBulk(r.Context(), actor.UserID, deckIDs, humanName)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	var read map[int64]domain.Deck
	if actor.Kind == domain.ActorOperator {
		read, err = h.listDraftsAsRead(r.Context(), list, blockStatsByDeck, previewsByDeck)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return none, false
		}
	}
	h.maskDecksForViewer(r.Context(), actor.UserID, list)
	answered, err := h.deps.Content.AnsweredDecks(r.Context(), deckIDs)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	turns, err := h.deps.Content.DeckTurns(r.Context(), list, deckFiledStates(humanStatesByDeck), read, answered)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, false
	}
	items := deckListRows(list, humanName, blockStatsByDeck, remarkCountsByDeck, humanStatesByDeck, previewsByDeck, turns, h.deps.DBReady)
	for i := range items {
		items[i].Answered = answered[items[i].ID]
	}
	return deckListResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	}, true
}

func (h *Handler) handleGetDeck(w http.ResponseWriter, r *http.Request) {
	if detail, _, ok := h.readDeckDetail(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, detail)
	}
}

func (h *Handler) handleUIGetDeck(w http.ResponseWriter, r *http.Request) {
	detail, deck, ok := h.readDeckDetail(w, r)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	view, err := h.deps.Content.DeckVersionView(r.Context(), actor, threadID, deck, versionAsked(r, detail.Round))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if view != nil {
		shown := deck
		shown.Blocks = domain.VisibleBlocks(deck.Blocks, view)
		detail.ToReview = domain.AwaitedDecisions(shown.Blocks)
	}
	round := httpx.QueryInt(r, "round", 0)
	httpx.WriteJSON(w, http.StatusOK, uiDeckDetailResponse{
		Reader:             h.deckReader(r.Context(), actor, deckGesture{threadID: threadID, deckID: deck.ID, round: &round}),
		VersionView:        versionViewToJSON(view),
		DeckDetailResponse: detail,
		OriginAnswerable:   h.originAnswerable(r, actor, deck),
	})
}

func (h *Handler) readDeckDetail(w http.ResponseWriter, r *http.Request) (deckDetailResponse, domain.Deck, bool) {
	var none deckDetailResponse
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	requestedRound := httpx.QueryInt(r, "round", 0)
	deck, rounds, servedRound, err := h.deckWithCorrections(r, actor, threadID, deckID, requestedRound)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	h.maskDeckForViewer(r.Context(), actor.UserID, &deck)
	out, err := h.deckResponse(r.Context(), actor, threadID, deck, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	if servedRound > 0 {
		// the delivered round, as the human last received it: reviewed, not the draft
		out.Round = servedRound
		out.State = "reviewed"
	}
	if out.Blocks != nil {
		h.EnrichBlocksWithPreviousVerdicts(r.Context(), *out.Blocks)
	}
	roundsOut := make([]deckRoundResponse, 0, len(rounds))
	for _, rnd := range rounds {
		roundsOut = append(roundsOut, deckRoundResponse{
			N:          rnd.N,
			ReadyAt:    httpx.OptionalTimeString(rnd.ReadyAt),
			ReviewedAt: httpx.OptionalTimeString(rnd.ReviewedAt),
		})
	}
	out.Rounds = &roundsOut
	answered, err := h.deps.Content.AnsweredDecks(r.Context(), []int64{deck.ID})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	out.Answered = answered[deck.ID]
	humanName := h.deps.LookupHumanDisplayName(r.Context(), actor.UserID)
	detail, err := h.buildDeckDetail(r, actor, threadID, deck, out, humanName)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return none, domain.Deck{}, false
	}
	return detail, deck, true
}

// deckForRoundRead reads the deck a caller may see. A human reads the last round
// delivered to them: the round its author is still writing stays out of sight until
// marked ready; agents read the current round (#138).
func (h *Handler) deckForRoundRead(r *http.Request, actor domain.Actor, threadID, deckID int64, requestedRound int) (domain.Deck, []domain.DeckRoundSummary, int, error) {
	archived := httpx.QueryBool(r, "archived")
	deck, rounds, err := h.deps.Content.GetDeckForRound(r.Context(), actor, threadID, deckID, archived, requestedRound)
	if err != nil {
		return domain.Deck{}, nil, 0, err
	}
	servedRound := 0
	if actor.Kind != domain.ActorOperator {
		return deck, rounds, servedRound, nil
	}
	served := domain.DeckRoundForHuman(deck.State, deck.Round, requestedRound)
	if served == requestedRound {
		return deck, rounds, servedRound, nil
	}
	deck, rounds, err = h.deps.Content.GetDeckForRound(r.Context(), actor, threadID, deckID, archived, served)
	if err != nil {
		return domain.Deck{}, nil, 0, err
	}
	servedRound = served
	kept := rounds[:0]
	for _, rnd := range rounds {
		if rnd.N <= served {
			kept = append(kept, rnd)
		}
	}
	return deck, kept, servedRound, nil
}

// buildDeckDetail adds what only the detail screen asks for: the aggregates, the
// human read state, the feedback of a review deck and the references its texts hold.
func (h *Handler) buildDeckDetail(r *http.Request, actor domain.Actor, threadID int64, deck domain.Deck, out DeckResponse, humanName string) (deckDetailResponse, error) {
	modAt := deck.CreatedAt
	openPropsTotal := 0
	for _, b := range deck.Blocks {
		if b.UpdatedAt.After(modAt) {
			modAt = b.UpdatedAt
		}
		openPropsTotal += len(b.OpenProposals)
	}
	globalRemarks := make([]remarkResponse, 0, len(deck.GlobalRemarks))
	for _, rm := range deck.GlobalRemarks {
		globalRemarks = append(globalRemarks, remarkToJSON(rm))
	}

	detail := deckDetailResponse{
		DeckResponse:       out,
		HumanSeesChangeNow: h.humanSeesDeckChangeNow(r.Context(), actor, threadID, deck),
		ModifiedAt:         modAt.UTC().Format(time.RFC3339Nano),
		GlobalRemarks:      globalRemarks,
		OpenProposals:      openPropsTotal,
		ToReview:           domain.AwaitedDecisions(deck.Blocks),
		HumanState:         h.lookupDeckHumanState(r.Context(), actor.UserID, deck.ID, humanName),
	}
	if fb := h.lookupDeckFeedback(r.Context(), actor, threadID, deck.ID, deck.Nature); fb != nil {
		detail.Feedback = fb
	}
	refTexts := make([]string, 0, len(deck.Blocks)+len(deck.GlobalRemarks))
	for _, b := range deck.Blocks {
		if b.Content != nil && *b.Content != "" {
			refTexts = append(refTexts, *b.Content)
		}
		for _, rm := range b.Remarks {
			if rm.Body != "" {
				refTexts = append(refTexts, rm.Body)
			}
		}
	}
	for _, rm := range deck.GlobalRemarks {
		if rm.Body != "" {
			refTexts = append(refTexts, rm.Body)
		}
	}
	if refs := h.reads().ResolveTextRefs(r.Context(), actor, refTexts...); refs != nil {
		detail.Refs = refs
	}
	pending, err := h.lookupDeckPendingRemarks(r.Context(), actor, threadID, deck)
	if err != nil {
		return deckDetailResponse{}, err
	}
	detail.PendingRemarkIDs = pending
	detail.PendingRemarks = len(pending)
	return detail, nil
}

func (h *Handler) handleSetDeckReady(w http.ResponseWriter, r *http.Request) {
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
		Withdraw bool `json:"withdraw"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Content.SetDeckReady(r.Context(), actor, threadID, deckID, body.Withdraw)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckOut, err := h.deckResponse(r.Context(), actor, threadID, res.Deck, true)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deckReadyResponse{
		Deck:               deckOut,
		HumanSeesChangeNow: h.humanSeesDeckChangeNow(r.Context(), actor, threadID, res.Deck),
		Round:              res.Round,
		Blocks:             res.Blocks,
		Files:              res.Files,
		Warnings:           domain.DeckWarnings(res.Deck),
	})
}

// deckListRows builds the list rows: the deck payload plus the aggregates and the
// preview its screen shows.
func deckListRows(
	list []domain.Deck,
	humanName string,
	blockStatsByDeck map[int64]deckBlockStats,
	remarkCountsByDeck map[int64]int,
	humanStatesByDeck map[int64]deckHumanState,
	previewsByDeck map[int64]DeckPreview,
	turns map[int64]domain.DeckTurn,
	databaseAvailable bool,
) []deckListItemResponse {
	items := make([]deckListItemResponse, 0, len(list))
	for _, dk := range list {
		item := deckListItemResponse{DeckResponse: DeckToJSON(dk, false)}
		if turn, ok := turns[dk.ID]; ok {
			item.Turn = turn
		}
		modAt := dk.CreatedAt
		toReview := 0
		versionMax := 1
		if st, ok := blockStatsByDeck[dk.ID]; ok {
			item.BlockCount = st.blockCount
			toReview = st.toReview
			if st.versionMax > 1 {
				versionMax = st.versionMax
			}
			if st.maxUpdated != nil && st.maxUpdated.After(modAt) {
				modAt = *st.maxUpdated
			}
		} else if databaseAvailable {
			item.BlockCount = 0
		}
		humanState, ok := humanStatesByDeck[dk.ID]
		if !ok {
			humanState = defaultDeckHumanState(humanName)
		}
		item.AudienceHuman = httpx.OptionalString(humanName)
		item.ModifiedAt = modAt.UTC().Format(time.RFC3339Nano)
		item.Remarks = remarkCountsByDeck[dk.ID]
		item.ToReview = toReview
		item.VersionMax = versionMax
		item.HumanState = humanState
		applyDeckListPreview(&item, previewsByDeck[dk.ID])
		items = append(items, item)
	}
	return items
}

func versionAsked(r *http.Request, current int) int {
	if asked := httpx.QueryInt(r, "round", 0); asked > 0 && asked < current {
		return asked
	}
	return current
}

func versionViewToJSON(view *domain.DeckVersionView) *apiv3.DeckVersionView {
	if view == nil {
		return nil
	}
	out := &apiv3.DeckVersionView{Since: view.Since, Hidden: view.Hidden, Removed: []apiv3.DeckRemovedPanel{}}
	for _, p := range view.Removed {
		out.Removed = append(out.Removed, apiv3.DeckRemovedPanel{ID: p.ID, Excerpt: p.Excerpt})
	}
	return out
}

func deckFiledStates(states map[int64]deckHumanState) map[int64]bool {
	filed := make(map[int64]bool, len(states))
	for id, state := range states {
		filed[id] = state.State == "filed"
	}
	return filed
}

func (h *Handler) listDraftsAsRead(ctx context.Context, list []domain.Deck, stats map[int64]deckBlockStats, previews map[int64]DeckPreview) (map[int64]domain.Deck, error) {
	read, err := h.deps.Content.VersionsReadUnderADraft(ctx, list)
	if err != nil {
		return nil, err
	}
	for i := range list {
		past, ok := read[list[i].ID]
		if !ok {
			continue
		}
		list[i].Title, list[i].Question, list[i].Nature = past.Title, past.Question, past.Nature
		st := stats[list[i].ID]
		st.blockCount, st.toReview, st.maxUpdated = len(past.Blocks), domain.OpenChoices(past.Blocks), list[i].ReadyAt
		stats[list[i].ID], previews[list[i].ID] = st, DeckPreviewOf(past.Blocks)
	}
	return read, nil
}
