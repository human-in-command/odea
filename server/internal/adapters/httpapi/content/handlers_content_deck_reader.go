package content

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type deckGesture struct {
	threadID int64
	deckID   int64
	round    *int
}

type uiDeckListItemResponse struct {
	deckListItemResponse
	Reader *apiv3.DeckReaderSummary `json:"reader,omitempty"`
}

type uiDeckListResponse struct {
	Items      []uiDeckListItemResponse `json:"items"`
	Total      int                      `json:"total"`
	HasMore    bool                     `json:"has_more"`
	NextCursor *string                  `json:"next_cursor"`
}

type uiBlockChangedResponse struct {
	blockChangedResponse
	Reader *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

type uiBlockRemarkCreatedResponse struct {
	blockRemarkCreatedResponse
	Reader *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

type uiGlobalRemarkCreatedResponse struct {
	globalRemarkCreatedResponse
	Reader *apiv3.DeckReaderDetail `json:"reader,omitempty"`
}

func (h *Handler) deckReaders(ctx context.Context, actor domain.Actor, deckIDs []int64) map[int64]domain.DeckReader {
	if actor.Kind != domain.ActorOperator || len(deckIDs) == 0 {
		return nil
	}
	readers, err := h.deps.LoadDeckReaders(ctx, actor.UserID, deckIDs)
	if err != nil {
		h.logReaderFailure(ctx, err)
		return nil
	}
	return readers
}

// deckReader never fails the request: it follows a write that is already committed, and
// a screen without `reader` reads the deck again.
func (h *Handler) deckReader(ctx context.Context, actor domain.Actor, gesture deckGesture) *apiv3.DeckReaderDetail {
	reader, found := h.deckReaders(ctx, actor, []int64{gesture.deckID})[gesture.deckID]
	if !found {
		return nil
	}
	thread, err := h.LoadThreadForDeckAction(ctx, actor, gesture.threadID, false)
	if err != nil {
		h.logReaderFailure(ctx, err)
		return nil
	}
	unsent, earlier, err := h.deps.Content.DeckUnsent(ctx, contentapp.DeckFeedbackSend{
		Actor: actor, Thread: thread, DeckID: gesture.deckID, Round: gesture.round,
	})
	if err != nil {
		h.logReaderFailure(ctx, err)
		return nil
	}
	if earlier != nil {
		reader = reader.OnEarlierVersion(earlier.Blocks)
	}
	return &apiv3.DeckReaderDetail{DeckReaderSummary: domain.DeckReaderSummaryOf(reader), Unsent: unsent}
}

func (h *Handler) logReaderFailure(ctx context.Context, err error) {
	logger := h.deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(ctx, "read deck reader state", "error", err)
}

func (h *Handler) handleUIListDecks(writer http.ResponseWriter, request *http.Request) {
	list, ok := h.listDecks(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	ids := make([]int64, len(list.Items))
	for i, item := range list.Items {
		ids[i] = item.ID
	}
	readers := h.deckReaders(request.Context(), actor, ids)
	out := uiDeckListResponse{
		Items: make([]uiDeckListItemResponse, len(list.Items)),
		Total: list.Total, HasMore: list.HasMore, NextCursor: list.NextCursor,
	}
	for i, item := range list.Items {
		out.Items[i].deckListItemResponse = item
		if reader, found := readers[item.ID]; found {
			summary := domain.DeckReaderSummaryOf(reader)
			out.Items[i].Reader = &summary
		}
	}
	httpx.WriteJSON(writer, http.StatusOK, out)
}

func (h *Handler) handleUISetBlockStatus(writer http.ResponseWriter, request *http.Request) {
	changed, gesture, ok := h.setBlockStatus(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	httpx.WriteJSON(writer, http.StatusOK, uiBlockChangedResponse{
		blockChangedResponse: changed, Reader: h.deckReader(request.Context(), actor, gesture),
	})
}

func (h *Handler) handleUIAddBlockRemark(writer http.ResponseWriter, request *http.Request) {
	created, gesture, ok := h.addUIBlockRemark(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	httpx.WriteJSON(writer, http.StatusCreated, uiBlockRemarkCreatedResponse{
		blockRemarkCreatedResponse: created, Reader: h.deckReader(request.Context(), actor, gesture),
	})
}

func (h *Handler) deckPreparationForUI(live domain.Deck) *apiv3.DeckPreparation {
	return domain.DeckPreparationOf(live, h.deps.Clock.Now().UTC())
}

func (h *Handler) stampBlockChangedBeforeAnswer(ctx context.Context, actor domain.Actor, deck domain.Deck, detail *deckDetailResponse) {
	if actor.Kind != domain.ActorOperator || detail == nil || detail.Blocks == nil || !h.deps.DBReady || actor.UserID <= 0 {
		return
	}
	if domain.DeckState(deck.State) != domain.DeckStateReady || deck.Audience == "agents" || deck.ReadyAt == nil {
		return
	}
	var seenAt *time.Time
	read, found, err := h.deps.Content.DeckReadState(ctx, actor.UserID, deck.ID)
	if err != nil {
		h.logReaderFailure(ctx, err)
	} else if found {
		seenAt = read.SeenAt
	}
	blocksByID := make(map[int64]domain.Block, len(deck.Blocks))
	for _, b := range deck.Blocks {
		blocksByID[b.ID] = b
	}
	blocks := *detail.Blocks
	for i := range blocks {
		if blk, ok := blocksByID[blocks[i].ID]; ok {
			blocks[i].ChangedAt = httpx.OptionalTimeString(domain.BlockChangedBeforeAnswer(deck, blk, seenAt))
		}
	}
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

func (h *Handler) handleUIAddDeckRemark(writer http.ResponseWriter, request *http.Request) {
	created, gesture, ok := h.addUIDeckRemark(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	httpx.WriteJSON(writer, http.StatusCreated, uiGlobalRemarkCreatedResponse{
		globalRemarkCreatedResponse: created, Reader: h.deckReader(request.Context(), actor, gesture),
	})
}
