package content

import (
	"context"
	"log/slog"
	"net/http"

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
	return &apiv3.DeckReaderDetail{DeckReaderSummary: readerSummary(reader), Unsent: unsent}
}

func (h *Handler) logReaderFailure(ctx context.Context, err error) {
	logger := h.deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(ctx, "read deck reader state", "error", err)
}

func readerSummary(reader domain.DeckReader) apiv3.DeckReaderSummary {
	return apiv3.DeckReaderSummary{State: reader.State, Remaining: reader.Remaining, Unread: reader.Unread}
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
			summary := readerSummary(reader)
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
	created, gesture, ok := h.addBlockRemark(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	httpx.WriteJSON(writer, http.StatusCreated, uiBlockRemarkCreatedResponse{
		blockRemarkCreatedResponse: created, Reader: h.deckReader(request.Context(), actor, gesture),
	})
}

func (h *Handler) handleUIAddDeckRemark(writer http.ResponseWriter, request *http.Request) {
	created, gesture, ok := h.addDeckRemark(writer, request)
	if !ok {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	httpx.WriteJSON(writer, http.StatusCreated, uiGlobalRemarkCreatedResponse{
		globalRemarkCreatedResponse: created, Reader: h.deckReader(request.Context(), actor, gesture),
	})
}
