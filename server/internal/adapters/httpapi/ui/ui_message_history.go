package ui

import (
	"context"
	"net/http"
	uiapp "odea/server/internal/app/ui"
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
	messageHistoryStep     = 5 * time.Minute
)

type historyMessage struct {
	ID       int64  `json:"id"`
	At       string `json:"at"`
	ThreadID int64  `json:"thread_id"`
	// AuthorCode is null for a human, a guest or another user's session.
	AuthorCode      *string `json:"author_code"`
	AuthorSessionID int64   `json:"author_session_id,omitempty"`
	AuthorHuman     bool    `json:"author_human"`
	// ReaderCodes holds the viewer's own sessions that received the message.
	ReaderCodes      []string `json:"reader_codes"`
	ReaderSessionIDs []int64  `json:"reader_session_ids,omitempty"`
}

type historyThread struct {
	ThreadID int64   `json:"thread_id"`
	OpenedAt string  `json:"opened_at"`
	ClosedAt *string `json:"closed_at"`
}

// historyContext is the context of the viewer's own sessions on a grid of StepS seconds
// starting at Since.
type historyContext struct {
	Since    string                  `json:"since"`
	StepS    int                     `json:"step_s"`
	Sessions []historySessionContext `json:"sessions"`
}

// historySessionContext holds the measured steps of one session: Tokens[i] is the prompt
// size at step Slots[i]. A step or a session without a measure is absent, never zero.
type historySessionContext struct {
	SessionCode string  `json:"session_code"`
	SessionID   int64   `json:"session_id,omitempty"`
	Slots       []int   `json:"slots"`
	Tokens      []int64 `json:"tokens"`
}

// MessageHistoryResponse is the payload of GET /api/v3/ui/message-history, messages oldest
// first. Truncated says older messages or less recently active threads of the period were
// left out. NextUntil is set when older messages were: they are read with until set to it,
// even when the context filter left this answer empty. Context and Lives are null unless asked for.
type MessageHistoryResponse struct {
	Since     string           `json:"since"`
	Until     string           `json:"until"`
	Truncated bool             `json:"truncated"`
	NextUntil *string          `json:"next_until"`
	Messages  []historyMessage `json:"messages"`
	Threads   []historyThread  `json:"threads"`
	Context   *historyContext  `json:"context"`
	Lives     *historyLives    `json:"lives"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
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
	until, err := h.historyUntil(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	payload, err := h.buildMessageHistory(r.Context(), actor, windowH, until, contextMode, unread)
	if err == nil && httpx.QueryBool(r, "with_context") {
		payload.Context, err = h.buildHistoryContext(r.Context(), actor.UserID, until.Add(-time.Duration(windowH)*time.Hour), until, contextMode, unread)
	}
	if err == nil && httpx.QueryBool(r, "with_lives") {
		payload.Lives, err = h.buildHistoryLives(r.Context(), actor.UserID, until.Add(-time.Duration(windowH)*time.Hour), until, contextMode, unread)
	}
	payload.Unread = unread.List()
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

// historyUntil reads the optional until parameter: the end of the period, now by default.
func (h *Handler) historyUntil(r *http.Request) (time.Time, error) {
	raw := r.URL.Query().Get("until")
	if raw == "" {
		return h.deps.Clock.Now().UTC(), nil
	}
	until, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"until must be an RFC3339 time.",
			"Pass the at value of the oldest message received, or leave until out.",
			apiv3.FieldProblem{Name: "until", Problem: "must be a valid RFC3339 timestamp"},
		)
	}
	return until.UTC(), nil
}

func (h *Handler) buildMessageHistory(ctx context.Context, actor domain.Actor, windowH int, until time.Time, contextMode string, unread *uiapp.UnreadParts) (MessageHistoryResponse, error) {
	since := until.Add(-time.Duration(windowH) * time.Hour)
	// One row past the limit tells whether the period holds more.
	messages, err := h.deps.UI.ListMessageHistory(ctx, actor.UserID, since, until, messageHistoryLimit+1)
	if err != nil {
		return MessageHistoryResponse{}, err
	}
	spans, err := h.deps.UI.ListThreadSpans(ctx, actor.UserID, since, until, messageHistorySpans+1)
	if err != nil {
		return MessageHistoryResponse{}, err
	}
	truncated := len(messages) > messageHistoryLimit || len(spans) > messageHistorySpans
	// Taken before the context filter, which may drop every message of the slice.
	var nextUntil *string
	if len(messages) > messageHistoryLimit {
		messages = messages[:messageHistoryLimit]
		nextUntil = httpx.PtrOf(messages[len(messages)-1].CreatedAt.UTC().Format(time.RFC3339Nano))
	}
	spans = spans[:min(len(spans), messageHistorySpans)]
	if contextMode != "" && contextMode != domain.SpaceKeyAll {
		messages, spans = h.filterHistoryByContext(ctx, actor.UserID, messages, spans, contextMode, unread)
	}
	out := messageHistoryOf(actor.UserID, messages, spans)
	out.Since, out.Until = since.Format(time.RFC3339Nano), until.Format(time.RFC3339Nano)
	out.Truncated, out.NextUntil = truncated, nextUntil
	return out, nil
}

// buildHistoryContext reads the context of the period. The grid starts on a whole step, so
// that slices of the period share it.
func (h *Handler) buildHistoryContext(ctx context.Context, userID int64, since, until time.Time, contextMode string, unread *uiapp.UnreadParts) (*historyContext, error) {
	from := since.Truncate(messageHistoryStep)
	points, err := h.deps.UI.ListContextPoints(ctx, userID, from, until, messageHistoryStep)
	if err != nil {
		return nil, err
	}
	if contextMode != "" && contextMode != domain.SpaceKeyAll {
		ids := make([]int64, 0, len(points))
		for _, p := range points {
			ids = append(ids, p.SessionID)
		}
		spaces, spacesUnread := h.LoadSessionSpaces(ctx, userID, slices.Compact(ids))
		unread.Add(spacesUnread...)
		points = slices.DeleteFunc(points, func(p uiports.UIContextPointRow) bool {
			return !domain.SpaceSetVisible(spaces[p.SessionID], contextMode)
		})
	}
	return historyContextOf(from, points), nil
}

// historyContextOf groups the points, ordered by session then step, by session.
func historyContextOf(from time.Time, points []uiports.UIContextPointRow) *historyContext {
	out := &historyContext{
		Since:    from.Format(time.RFC3339),
		StepS:    int(messageHistoryStep / time.Second),
		Sessions: []historySessionContext{},
	}
	for _, p := range points {
		if n := len(out.Sessions); n == 0 || out.Sessions[n-1].SessionID != p.SessionID || out.Sessions[n-1].SessionCode != p.SessionCode {
			out.Sessions = append(out.Sessions, historySessionContext{SessionCode: p.SessionCode, SessionID: p.SessionID})
		}
		last := &out.Sessions[len(out.Sessions)-1]
		last.Slots, last.Tokens = append(last.Slots, p.Slot), append(last.Tokens, p.Tokens)
	}
	return out
}

// filterHistoryByContext drops the messages and threads of the other context. The
// contexts' unread parts are named: a thread that could not be read leaves with its
// messages, and the answer says so.
func (h *Handler) filterHistoryByContext(ctx context.Context, userID int64, messages []uiports.UIHistoryMessageRow, spans []uiports.UIThreadSpanRow, mode string, unread *uiapp.UnreadParts) ([]uiports.UIHistoryMessageRow, []uiports.UIThreadSpanRow) {
	ids := make([]int64, 0, len(spans))
	for _, s := range spans {
		ids = append(ids, s.ThreadID)
	}
	for _, m := range messages {
		ids = append(ids, m.ThreadID)
	}
	slices.Sort(ids)
	contexts := h.reads().LoadThreadContexts(ctx, userID, slices.Compact(ids))
	for _, c := range contexts {
		unread.Add(c.Unread...)
	}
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

			ReaderSessionIDs: slices.Clone(m.ReaderSessionIDs),
		}
		if !m.AuthorHuman && !m.AuthorGuest && !httpx.IsForeignOwner(userID, m.AuthorOwnerID) {
			item.AuthorCode = httpx.NullableStrPtr(m.AuthorCode)
			item.AuthorSessionID = m.AuthorSessionID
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
