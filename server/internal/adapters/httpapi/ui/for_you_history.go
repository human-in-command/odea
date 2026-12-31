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
// still carry a cursor. Entries holds settled non-question decisions on the
// initial page, newest first by decision timestamp.
type ForYouHistoryPayloadJSON struct {
	Entries        []ForYouHistoryEntryJSON `json:"entries"`
	Items          []ForYouHistoryItemJSON  `json:"items"`
	NextCursor     *string                  `json:"next_cursor"`
	PreviousCursor *string                  `json:"previous_cursor"`
	Refs           *httpx.TextRefsResponse  `json:"refs,omitempty"`
	Tints          *apiv3.ThreadTints       `json:"tints,omitempty"`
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
	Waiting        bool                 `json:"waiting"`
	WithdrawnAt    *string              `json:"withdrawn_at,omitempty"`
	WithdrawnBy    apiv3.QuestionCloser `json:"withdrawn_by,omitempty"`
	ThreadClosedAt *string              `json:"thread_closed_at,omitempty"`
}

// ForYouHistoryEntryJSON is one settled non-question decision in history.
type ForYouHistoryEntryJSON struct {
	httpx.ForYouSpaces
	ActorAgentType        string                     `json:"actor_agent_type,omitempty"`
	ActorExternal         bool                       `json:"actor_external,omitempty"`
	ActorHandle           string                     `json:"actor_handle,omitempty"`
	ActorOwnerDisplayName string                     `json:"actor_owner_display_name,omitempty"`
	ActorPublicNameSource string                     `json:"actor_public_name_source,omitempty"`
	ActorRef              string                     `json:"actor_ref,omitempty"`
	ActorRepo             *string                    `json:"actor_repo,omitempty"`
	ActorSessionCode      *string                    `json:"actor_session_code,omitempty"`
	ActorSessionRole      *string                    `json:"actor_session_role,omitempty"`
	BaseVersion           *int                       `json:"base_version,omitempty"`
	ColorHex              string                     `json:"color_hex,omitempty"`
	ColorSlot             *int                       `json:"color_slot,omitempty"`
	CreatedAt             string                     `json:"created_at"`
	DecidedAt             string                     `json:"decided_at"`
	DecidedBy             string                     `json:"decided_by,omitempty"`
	DecidedByMe           bool                       `json:"decided_by_me"`
	DeckBlocksDecided     int                        `json:"deck_blocks_decided,omitempty"`
	DeckBlocksTotal       int                        `json:"deck_blocks_total,omitempty"`
	DeckRound             *int                       `json:"deck_round,omitempty"`
	Detail                string                     `json:"detail,omitempty"`
	DurationH             *int                       `json:"duration_h,omitempty"`
	ID                    int64                      `json:"id"`
	Kind                  apiv3.ForYouHistoryKind    `json:"kind"`
	MachineID             *int64                     `json:"machine_id,omitempty"`
	MachineName           string                     `json:"machine_name,omitempty"`
	NewVersion            *int                       `json:"new_version,omitempty"`
	Outcome               apiv3.ForYouHistoryOutcome `json:"outcome"`
	RepositoryID          *int64                     `json:"repository_id,omitempty"`
	RepositoryKey         string                     `json:"repository_key,omitempty"`
	RequestedIP           string                     `json:"requested_ip,omitempty"`
	SessionID             *int64                     `json:"session_id,omitempty"`
	Setting               apiv3.SubscriptionSetting  `json:"setting,omitempty"`
	SubState              string                     `json:"sub_state,omitempty"`
	Summary               string                     `json:"summary,omitempty"`
	ThreadID              *int64                     `json:"thread_id,omitempty"`
	ThreadSubject         string                     `json:"thread_subject,omitempty"`
	Title                 string                     `json:"title"`
	Tool                  string                     `json:"tool,omitempty"`
	UserCode              string                     `json:"user_code,omitempty"`
	Value                 string                     `json:"value,omitempty"`
	ValueBefore           string                     `json:"value_before,omitempty"`
}

func (e *ForYouHistoryEntryJSON) SpacedThreadID() int64 {
	if e.ThreadID != nil {
		return *e.ThreadID
	}
	return 0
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

func ForYouHistoryEntryOf(row uiports.UIForYouHistoryEntryRow) ForYouHistoryEntryJSON {
	out := ForYouHistoryEntryJSON{
		ActorHandle:       row.ActorHandle,
		ActorRepo:         row.ActorRepo,
		ActorSessionCode:  row.ActorSessionCode,
		ActorSessionRole:  row.ActorSessionRole,
		BaseVersion:       row.BaseVersion,
		CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339Nano),
		DecidedAt:         row.DecidedAt.UTC().Format(time.RFC3339Nano),
		DecidedBy:         row.DecidedBy,
		DecidedByMe:       row.DecidedByMe,
		DeckBlocksDecided: row.DeckBlocksDecided,
		DeckBlocksTotal:   row.DeckBlocksTotal,
		DeckRound:         row.DeckRound,
		Detail:            row.Detail,
		DurationH:         row.DurationH,
		ID:                row.ID,
		Kind:              row.Kind,
		MachineID:         row.MachineID,
		MachineName:       row.MachineName,
		NewVersion:        row.NewVersion,
		Outcome:           row.Outcome,
		RepositoryID:      row.RepositoryID,
		RepositoryKey:     row.RepositoryKey,
		RequestedIP:       row.RequestedIP,
		SessionID:         row.SessionID,
		Setting:           row.Setting,
		SubState:          row.SubState,
		Summary:           row.Summary,
		ThreadID:          row.ThreadID,
		ThreadSubject:     row.ThreadSubject,
		Title:             row.Title,
		Tool:              row.Tool,
		UserCode:          row.UserCode,
		Value:             row.Value,
		ValueBefore:       row.ValueBefore,
	}
	out.SetSpaces(domain.SpaceSet{Keys: row.Spaces, AllSpaces: row.AllSpaces})
	if repo := row.ActorRepo; repo != nil && domain.HasProjectName(*repo) {
		slot, _ := domain.ProjectColor(*repo, nil, nil)
		if row.ColorSlot != nil {
			slot = *row.ColorSlot
		}
		out.ColorSlot, out.ColorHex = &slot, row.ColorHex
	}
	if row.ActorExternal {
		out.ActorExternal = true
		if row.ActorAgentType != "" {
			out.ActorAgentType = httpx.FormatAgentTypeV3(row.ActorAgentType)
		}
		out.ActorPublicNameSource = row.ActorPublicNameSrc
		out.ActorOwnerDisplayName = row.ActorOwnerName
		out.ActorRef = row.ActorRef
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

func (h *Handler) handleUIForYouHistory(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/for-you/history", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		r = r.WithContext(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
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
		payload, err := h.forYouHistoryPayload(r.Context(), actor, page, mode)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, payload)
	})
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

func (h *Handler) forYouHistoryPayload(ctx context.Context, actor domain.Actor, page uiapp.ForYouHistoryPage, mode string) (ForYouHistoryPayloadJSON, error) {
	now := h.deps.Clock.Now().UTC()
	out := ForYouHistoryPayloadJSON{
		Entries:        make([]ForYouHistoryEntryJSON, 0, len(page.Entries)),
		Items:          make([]ForYouHistoryItemJSON, 0, len(page.Rows)),
		NextCursor:     historyCursor(page.Next),
		PreviousCursor: historyCursor(page.Previous),
	}
	if len(page.Rows) == 0 && len(page.Entries) == 0 {
		return out, nil
	}
	threadIDs := make(map[int64]struct{}, len(page.Rows)+len(page.Entries))
	sessionIDs := make(map[int64]struct{})
	for _, row := range page.Rows {
		out.Items = append(out.Items, ForYouHistoryItemOf(row, now))
		threadIDs[row.ThreadID] = struct{}{}
	}
	for _, row := range page.Entries {
		out.Entries = append(out.Entries, ForYouHistoryEntryOf(row))
		if row.ThreadID != nil && *row.ThreadID > 0 {
			threadIDs[*row.ThreadID] = struct{}{}
		}
		if row.Kind == apiv3.ForYouHistoryKindPermission && row.SessionID != nil && *row.SessionID > 0 {
			sessionIDs[*row.SessionID] = struct{}{}
		}
	}
	if len(threadIDs) > 0 {
		contexts := h.reads().LoadThreadContexts(ctx, actor.UserID, httpx.MapKeys(threadIDs))
		httpx.ApplyThreadSpaces(out.Items, contexts)
		applyEntryThreadSpaces(out.Entries, contexts)
	}
	if len(sessionIDs) > 0 {
		spaces, unread := h.LoadSessionSpaces(ctx, actor.UserID, httpx.MapKeys(sessionIDs))
		if len(unread) > 0 && mode != "" && mode != domain.SpaceKeyAll {
			return ForYouHistoryPayloadJSON{}, domain.Unavailable(fmt.Errorf("spaces of sessions could not be read: %v", unread))
		}
		applyEntrySessionSpaces(out.Entries, spaces)
	}
	if mode != "" && mode != domain.SpaceKeyAll {
		out.Entries = filterHistoryEntriesBySpace(out.Entries, mode)
	}
	h.tintHistory(ctx, actor.UserID, &out)
	h.markHistoryDepartures(ctx, out.Items)
	out.Refs = h.reads().ResolveTextRefs(ctx, actor, forYouHistoryRefTexts(out.Items, out.Entries)...)
	return out, nil
}

func (h *Handler) tintHistory(ctx context.Context, userID int64, page *ForYouHistoryPayloadJSON) {
	authors := make([]tintedAuthor, 0, len(page.Items)+len(page.Entries))
	for _, i := range page.Items {
		authors = append(authors, tintedAuthor{session: i.AuthorSessionCode, repo: i.AuthorRepo})
	}
	for _, e := range page.Entries {
		authors = append(authors, tintedAuthor{session: e.ActorSessionCode, repo: e.ActorRepo})
	}
	page.Tints = h.cardTints(ctx, userID, authors)
	for i := range page.Items {
		item := &page.Items[i]
		applyProjectColors(page.Tints, item.AuthorRepo, &item.ColorSlot, &item.ColorHex)
	}
	for i := range page.Entries {
		entry := &page.Entries[i]
		applyProjectColors(page.Tints, entry.ActorRepo, &entry.ColorSlot, &entry.ColorHex)
	}
}

func applyEntryThreadSpaces(entries []ForYouHistoryEntryJSON, contexts map[int64]httpx.ThreadContext) {
	for i := range entries {
		if tid := entries[i].SpacedThreadID(); tid > 0 {
			if c, ok := contexts[tid]; ok {
				entries[i].SetSpaces(c.Spaces)
			}
		}
	}
}

func applyEntrySessionSpaces(entries []ForYouHistoryEntryJSON, spaces map[int64]domain.SpaceSet) {
	for i := range entries {
		if entries[i].Kind == apiv3.ForYouHistoryKindPermission && entries[i].SessionID != nil {
			if s, ok := spaces[*entries[i].SessionID]; ok {
				entries[i].SetSpaces(s)
			}
		}
	}
}

func filterHistoryEntriesBySpace(entries []ForYouHistoryEntryJSON, mode string) []ForYouHistoryEntryJSON {
	kept := make([]ForYouHistoryEntryJSON, 0, len(entries))
	for _, e := range entries {
		if e.Kind == apiv3.ForYouHistoryKindEnrollment || e.Kind == apiv3.ForYouHistoryKindLaunchConsent {
			kept = append(kept, e)
			continue
		}
		if domain.SpaceSetVisible(e.SpaceSet(), mode) {
			kept = append(kept, e)
		}
	}
	return kept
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

func forYouHistoryRefTexts(items []ForYouHistoryItemJSON, entries []ForYouHistoryEntryJSON) []string {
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
	for _, e := range entries {
		if e.Summary != "" {
			texts = append(texts, e.Summary)
		}
		if e.Detail != "" {
			texts = append(texts, e.Detail)
		}
	}
	return append(ForYouQuestionRefTexts(questions), texts...)
}
