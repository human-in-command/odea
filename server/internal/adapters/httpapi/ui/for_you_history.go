package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

const (
	forYouHistoryDefaultLimit = 50
	forYouHistoryMaxLimit     = 100
)

// ForYouHistoryPayloadJSON is the response of GET /api/v3/ui/for-you/history.
// Items are newest first. next_cursor is the after of the older page and
// previous_cursor the before of the newer one, each null only when nothing is
// left on that side; a page may hold fewer items than asked, even none, and
// still carry a cursor.
type ForYouHistoryPayloadJSON struct {
	Items          []ForYouHistoryItemJSON `json:"items"`
	NextCursor     *string                 `json:"next_cursor"`
	PreviousCursor *string                 `json:"previous_cursor"`
	Refs           *httpx.TextRefsResponse `json:"refs,omitempty"`
}

// ForYouHistoryItemJSON is a question of the history: what For You shows of it,
// then what became of it.
type ForYouHistoryItemJSON struct {
	ForYouQuestionJSON
	AnswerOptions []int   `json:"answer_options,omitempty"`
	AnswerText    string  `json:"answer_text,omitempty"`
	AnsweredAt    *string `json:"answered_at,omitempty"`
	// AnsweredByName is absent on an automatic answer, which nobody gave.
	AnsweredByName string                 `json:"answered_by_name,omitempty"`
	Auto           *ForYouHistoryAutoJSON `json:"auto,omitempty"`
	// Waiting is true while For You still waits for the person on this question.
	Waiting bool `json:"waiting"`
	// WithdrawnAt is when the question was withdrawn or closed; WithdrawnBy tells by whom,
	// absent for a question withdrawn before that was recorded.
	WithdrawnAt *string              `json:"withdrawn_at,omitempty"`
	WithdrawnBy apiv3.QuestionCloser `json:"withdrawn_by,omitempty"`
	// ThreadClosedAt is when the thread closed: the question can no longer be answered.
	ThreadClosedAt *string `json:"thread_closed_at,omitempty"`
}

// ForYouHistoryAutoJSON is the automatic answer of a question.
type ForYouHistoryAutoJSON struct {
	CorrectedAt *string `json:"corrected_at,omitempty"`
	// Correction is the right answer the person gave.
	Correction string                 `json:"correction,omitempty"`
	Option     *int                   `json:"option,omitempty"`
	SentAt     *string                `json:"sent_at,omitempty"`
	Status     apiv3.AutoAnswerStatus `json:"status"`
}

func historyTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func historyCursor(id int64) *string {
	if id <= 0 {
		return nil
	}
	s := strconv.FormatInt(id, 10)
	return &s
}

// ForYouHistoryItemOf renders one question of the history.
func ForYouHistoryItemOf(row uiports.UIForYouHistoryRow, now time.Time) ForYouHistoryItemJSON {
	out := ForYouHistoryItemJSON{
		ForYouQuestionJSON: ForYouQuestionOf(row.UIPendingRequest, now),
		AnswerOptions:      row.AnswerOptions,
		AnswerText:         row.AnswerText,
		AnsweredAt:         historyTime(row.AnsweredAt),
		AnsweredByName:     row.AnsweredByName,
		Waiting:            row.Waiting,
		WithdrawnAt:        historyTime(row.WithdrawnAt),
		WithdrawnBy:        apiv3.QuestionCloser(row.WithdrawnBy),
		ThreadClosedAt:     historyTime(row.ThreadClosedAt),
	}
	if !row.Waiting {
		out.Late, out.RemindBack = nil, false
	}
	status := apiv3.AutoAnswerStatus(row.AutoStatus)
	if status == "" {
		return out
	}
	out.Auto = &ForYouHistoryAutoJSON{
		CorrectedAt: historyTime(row.AutoCorrectedAt),
		Option:      row.AutoOption,
		SentAt:      historyTime(row.AutoSentAt),
		Status:      status,
	}
	if right, ok := domain.AutoAnswerCorrectionRight(row.CorrectionMessage); ok {
		out.Auto.Correction = right
	}
	// The answer is stored under the person's name, who did not give it.
	if status != apiv3.AutoAnswerStatusHeld {
		out.AnsweredByName = ""
	}
	return out
}

// forYouHistoryParams reads the position, at most one of after, before and
// around, and the page size.
func forYouHistoryParams(r *http.Request) (uiapp.ForYouHistoryPageInput, error) {
	in := uiapp.ForYouHistoryPageInput{Limit: forYouHistoryDefaultLimit}
	query := r.URL.Query()
	positions := 0
	for _, p := range []struct {
		name string
		to   *int64
	}{{"after", &in.After}, {"before", &in.Before}, {"around", &in.Around}} {
		if !query.Has(p.name) {
			continue
		}
		positions++
		id, err := httpx.ParsePositiveID(query.Get(p.name), p.name)
		if err != nil {
			return in, err
		}
		*p.to = id
	}
	if positions > 1 {
		return in, domain.NewRefusal(http.StatusBadRequest, apiv3.CodeInvalidField,
			"Only one of after, before and around can be given.",
			"Keep one of them and retry the request.")
	}
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > forYouHistoryMaxLimit {
			return in, domain.InvalidInput(apiv3.CodeInvalidField,
				"limit must be between 1 and "+strconv.Itoa(forYouHistoryMaxLimit)+".",
				"Fix the limit parameter and retry the request.",
				apiv3.FieldProblem{Name: "limit", Problem: "out of range"})
		}
		in.Limit = n
	}
	return in, nil
}

func (h *Handler) handleUIForYouHistory(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}
	mode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in, err := forYouHistoryParams(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in.UserID = actor.UserID
	if mode != "" && mode != domain.SpaceKeyAll {
		in.Visible = h.threadsInSpace(actor.UserID, mode)
	}
	page, err := h.deps.UI.ForYouHistory(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.forYouHistoryPayload(r.Context(), actor, page))
}

// threadsInSpace is the space filter of For You over a batch of threads.
func (h *Handler) threadsInSpace(userID int64, mode string) uiapp.ForYouThreadFilter {
	return func(ctx context.Context, threadIDs []int64) (map[int64]bool, error) {
		return threadsVisibleIn(h.reads().LoadThreadContexts(ctx, userID, threadIDs), threadIDs, mode)
	}
}

// threadsVisibleIn judges each thread on its context. A filter hides what it
// cannot read, which would skip questions, so it refuses instead.
func threadsVisibleIn(contexts map[int64]httpx.ThreadContext, threadIDs []int64, mode string) (map[int64]bool, error) {
	out := make(map[int64]bool, len(threadIDs))
	for _, id := range threadIDs {
		thread, read := contexts[id]
		if !read || thread.Spaces.Unreadable {
			return nil, domain.Unavailable(fmt.Errorf("spaces of thread %d could not be read", id))
		}
		out[id] = domain.SpaceSetVisible(thread.Spaces, mode)
	}
	return out, nil
}

// forYouHistoryPayload renders a page: spaces and departure times as For You
// gives them, and the references of its texts.
func (h *Handler) forYouHistoryPayload(ctx context.Context, actor domain.Actor, page uiapp.ForYouHistoryPage) ForYouHistoryPayloadJSON {
	now := h.deps.Clock.Now().UTC()
	out := ForYouHistoryPayloadJSON{
		Items:          make([]ForYouHistoryItemJSON, 0, len(page.Rows)),
		NextCursor:     historyCursor(page.Next),
		PreviousCursor: historyCursor(page.Previous),
	}
	if len(page.Rows) == 0 {
		return out
	}
	threadIDs := make(map[int64]struct{}, len(page.Rows))
	for _, row := range page.Rows {
		out.Items = append(out.Items, ForYouHistoryItemOf(row, now))
		threadIDs[row.ThreadID] = struct{}{}
	}
	httpx.ApplyThreadSpaces(out.Items, h.reads().LoadThreadContexts(ctx, actor.UserID, httpx.MapKeys(threadIDs)))
	h.markHistoryDepartures(ctx, out.Items)
	out.Refs = h.reads().ResolveTextRefs(ctx, actor, forYouHistoryRefTexts(out.Items)...)
	return out
}

// markHistoryDepartures gives the waiting questions about to be answered
// automatically their departure time.
func (h *Handler) markHistoryDepartures(ctx context.Context, items []ForYouHistoryItemJSON) {
	var waiting []ForYouQuestionJSON
	var at []int
	for i := range items {
		if items[i].Waiting {
			waiting = append(waiting, items[i].ForYouQuestionJSON)
			at = append(at, i)
		}
	}
	h.markAutoDepartures(ctx, waiting)
	for j, i := range at {
		items[i].AutoDepartsAt = waiting[j].AutoDepartsAt
	}
}

// forYouHistoryRefTexts collects the texts in which references are resolved.
func forYouHistoryRefTexts(items []ForYouHistoryItemJSON) []string {
	questions := make([]ForYouQuestionJSON, len(items))
	var texts []string
	for i, item := range items {
		questions[i] = item.ForYouQuestionJSON
		if item.AnswerText != "" {
			texts = append(texts, item.AnswerText)
		}
		if item.Auto != nil && item.Auto.Correction != "" {
			texts = append(texts, item.Auto.Correction)
		}
	}
	return append(ForYouQuestionRefTexts(questions), texts...)
}
