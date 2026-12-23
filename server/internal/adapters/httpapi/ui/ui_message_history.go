package ui

import (
	"context"
	"net/http"
	"slices"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// The history of the Network view (GET /api/v3/ui/message-history): when each message was
// written, in which thread, by which session and received by which, so a screen can replay
// the period. It carries no content and no title.

const (
	messageHistoryMaxHours = 24
	messageHistoryLimit    = 5000
	messageHistorySpans    = 1000
)

type historyMessage struct {
	ID       int64  `json:"id"`
	At       string `json:"at"`
	ThreadID int64  `json:"thread_id"`
	// AuthorCode is null for a human, a guest or another user's session.
	AuthorCode  *string `json:"author_code"`
	AuthorHuman bool    `json:"author_human"`
	// ReaderCodes holds the viewer's own sessions that received the message.
	ReaderCodes []string `json:"reader_codes"`
}

type historyThread struct {
	ThreadID int64   `json:"thread_id"`
	OpenedAt string  `json:"opened_at"`
	ClosedAt *string `json:"closed_at"`
}

// MessageHistoryResponse is the payload of GET /api/v3/ui/message-history, messages oldest
// first. Truncated says older messages or less recently active threads of the period were
// left out.
type MessageHistoryResponse struct {
	Since     string           `json:"since"`
	Until     string           `json:"until"`
	Truncated bool             `json:"truncated"`
	Messages  []historyMessage `json:"messages"`
	Threads   []historyThread  `json:"threads"`
}

func (h *Handler) handleUIMessageHistory(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	windowH, err := parseOptionalWindowHours(r.URL.Query().Get("window_h"), messageHistoryMaxHours)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if windowH < 1 || windowH > messageHistoryMaxHours {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"window_h must be between 1 and 24.",
			"Pass a window_h query parameter from 1 to 24.",
			apiv3.FieldProblem{Name: "window_h", Problem: "must be between 1 and 24"},
		))
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	payload, err := h.buildMessageHistory(r.Context(), actor, windowH, contextMode)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (h *Handler) buildMessageHistory(ctx context.Context, actor domain.Actor, windowH int, contextMode string) (MessageHistoryResponse, error) {
	until := h.deps.Clock.Now().UTC()
	since := until.Add(-time.Duration(windowH) * time.Hour)
	// One row past the limit tells whether the period holds more.
	messages, err := h.deps.UI.ListMessageHistory(ctx, actor.UserID, since, messageHistoryLimit+1)
	if err != nil {
		return MessageHistoryResponse{}, err
	}
	spans, err := h.deps.UI.ListThreadSpans(ctx, actor.UserID, since, messageHistorySpans+1)
	if err != nil {
		return MessageHistoryResponse{}, err
	}
	truncated := len(messages) > messageHistoryLimit || len(spans) > messageHistorySpans
	messages = messages[:min(len(messages), messageHistoryLimit)]
	spans = spans[:min(len(spans), messageHistorySpans)]
	if contextMode != "" && contextMode != domain.SpaceKeyAll {
		messages, spans = h.filterHistoryByContext(ctx, actor.UserID, messages, spans, contextMode)
	}
	out := messageHistoryOf(actor.UserID, messages, spans)
	out.Since, out.Until = since.Format(time.RFC3339), until.Format(time.RFC3339)
	out.Truncated = truncated
	return out, nil
}

// filterHistoryByContext drops the messages and threads of the other context.
func (h *Handler) filterHistoryByContext(ctx context.Context, userID int64, messages []uiports.UIHistoryMessageRow, spans []uiports.UIThreadSpanRow, mode string) ([]uiports.UIHistoryMessageRow, []uiports.UIThreadSpanRow) {
	ids := make([]int64, 0, len(spans))
	for _, s := range spans {
		ids = append(ids, s.ThreadID)
	}
	for _, m := range messages {
		ids = append(ids, m.ThreadID)
	}
	slices.Sort(ids)
	contexts := h.reads().LoadThreadContexts(ctx, userID, slices.Compact(ids))
	hidden := func(threadID int64) bool {
		return !domain.SpaceSetVisible(contexts[threadID].Spaces, mode)
	}
	messages = slices.DeleteFunc(messages, func(m uiports.UIHistoryMessageRow) bool { return hidden(m.ThreadID) })
	spans = slices.DeleteFunc(spans, func(s uiports.UIThreadSpanRow) bool { return hidden(s.ThreadID) })
	return messages, spans
}

// messageHistoryOf writes the rows, newest first, as the payload, oldest first. Another
// user's session and a guest keep no code, as in the recent feed.
func messageHistoryOf(userID int64, messages []uiports.UIHistoryMessageRow, spans []uiports.UIThreadSpanRow) MessageHistoryResponse {
	out := MessageHistoryResponse{
		Messages: make([]historyMessage, 0, len(messages)),
		Threads:  make([]historyThread, 0, len(spans)),
	}
	for _, m := range slices.Backward(messages) {
		item := historyMessage{
			ID:          m.ID,
			At:          m.CreatedAt.UTC().Format(time.RFC3339Nano),
			ThreadID:    m.ThreadID,
			AuthorHuman: m.AuthorHuman,
			ReaderCodes: append([]string{}, m.ReaderCodes...),
		}
		if !m.AuthorHuman && !m.AuthorGuest && !httpx.IsForeignOwner(userID, m.AuthorOwnerID) {
			item.AuthorCode = httpx.NullableStrPtr(m.AuthorCode)
		}
		out.Messages = append(out.Messages, item)
	}
	for _, s := range spans {
		item := historyThread{ThreadID: s.ThreadID, OpenedAt: s.OpenedAt.UTC().Format(time.RFC3339)}
		if s.ClosedAt != nil {
			item.ClosedAt = httpx.PtrOf(s.ClosedAt.UTC().Format(time.RFC3339))
		}
		out.Threads = append(out.Threads, item)
	}
	return out
}
