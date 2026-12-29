package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// threadContextScanPagesMax bounds how many pages of the unfiltered list one filtered request
// reads; past it, the request hands back a cursor and the client reads on.
const threadContextScanPagesMax = 25

// listThreadsInContext lists the threads visible under the work/personal context filter
// `mode` (`domain.ContextVisible` on each thread's derived context), with the same cursor
// pagination as the unfiltered list: it reads pages of the unfiltered list from the
// request's cursor until `limit` visible threads are found or the list ends, and returns
// the cursor of the last thread it consumed. It also returns the derived contexts of the
// threads it keeps, so they are not loaded twice. `known` holds contexts already derived
// for the list (first page); a thread missing from it is derived here. Every context read
// on the way — kept or hidden by the filter — names its unread parts in `unread`.
func (h *Handler) listThreadsInContext(ctx context.Context, actor domain.Actor, in messagingapp.ListThreadsInput, mode string, known map[int64]httpx.ThreadContext, unread *messagingapp.UnreadParts) (messagingapp.ThreadPage, map[int64]httpx.ThreadContext, error) {
	limit := domain.ClampPageLimit(in.Limit)
	in.Limit = limit
	out := messagingapp.ThreadPage{Items: make([]domain.ThreadDetail, 0, limit)}
	contexts := make(map[int64]httpx.ThreadContext, limit)
	for pages := 0; pages < threadContextScanPagesMax; pages++ {
		page, err := h.deps.Messaging.ListThreads(ctx, actor, in)
		if err != nil {
			return messagingapp.ThreadPage{}, nil, err
		}
		pageContexts := h.unknownThreadContexts(ctx, actor.UserID, page.Items, known)
		for _, th := range page.Items {
			c, ok := known[th.ID]
			if !ok {
				c = pageContexts[th.ID]
			}
			unread.Add(c.Unread...)
			if !domain.SpaceSetVisible(c.Spaces, mode) {
				continue
			}
			if len(out.Items) == limit {
				// A visible thread is left on this page: the next request starts after the
				// last one kept.
				out.HasMore = true
				out.NextCursor = fmt.Sprintf("%d", out.Items[limit-1].ID)
				return out, contexts, nil
			}
			out.Items = append(out.Items, th)
			contexts[th.ID] = c
		}
		if !page.HasMore || page.NextCursor == "" {
			out.HasMore = false
			out.NextCursor = ""
			return out, contexts, nil
		}
		next, err := strconv.ParseInt(page.NextCursor, 10, 64)
		if err != nil {
			return messagingapp.ThreadPage{}, nil, fmt.Errorf("thread list cursor %q: %w", page.NextCursor, err)
		}
		// Where the next request starts if this one stops here (page full or scan bound).
		out.HasMore = true
		out.NextCursor = page.NextCursor
		if len(out.Items) == limit {
			return out, contexts, nil
		}
		if in.BeforeID > 0 {
			in.BeforeID = next
		} else {
			in.AfterID = next
		}
	}
	return out, contexts, nil
}

// selectContextPageIDs selects the first `limit` thread IDs matching `mode`
// within at most `threadContextScanPagesMax` unfiltered pages of `ids`, returning
// the exact same kept IDs, contexts, HasMore, and NextCursor as listThreadsInContext.
func selectContextPageIDs(ids []int64, known map[int64]httpx.ThreadContext, mode string, limit int) (keptIDs []int64, contexts map[int64]httpx.ThreadContext, hasMore bool, nextCursor string) {
	keptIDs = make([]int64, 0, limit)
	contexts = make(map[int64]httpx.ThreadContext, limit)
	for offset, pages := 0, 0; pages < threadContextScanPagesMax && offset < len(ids); pages++ {
		end := offset + limit
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[offset:end]
		chunkHasMore := end < len(ids)
		for _, id := range chunk {
			c := known[id]
			if !domain.SpaceSetVisible(c.Spaces, mode) {
				continue
			}
			if len(keptIDs) == limit {
				return keptIDs, contexts, true, fmt.Sprintf("%d", keptIDs[limit-1])
			}
			keptIDs = append(keptIDs, id)
			contexts[id] = c
		}
		if !chunkHasMore {
			return keptIDs, contexts, false, ""
		}
		hasMore = true
		nextCursor = fmt.Sprintf("%d", chunk[len(chunk)-1])
		if len(keptIDs) == limit {
			return keptIDs, contexts, true, nextCursor
		}
		offset = end
	}
	return keptIDs, contexts, hasMore, nextCursor
}

// unknownThreadContexts derives the context of the threads of a page that
// known does not hold.
func (h *Handler) unknownThreadContexts(ctx context.Context, userID int64, threads []domain.ThreadDetail, known map[int64]httpx.ThreadContext) map[int64]httpx.ThreadContext {
	ids := make([]int64, 0, len(threads))
	for _, th := range threads {
		if _, ok := known[th.ID]; !ok {
			ids = append(ids, th.ID)
		}
	}
	return h.reads().LoadThreadContexts(ctx, userID, ids)
}

func (h *Handler) recordWriteRefusal(ctx context.Context, r *http.Request, actor domain.Actor, threadID int64, err error) {
	if h.deps.Conduct == nil || err == nil {
		return
	}
	status, env := domain.ToErrorResponse(err)
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		return
	}
	var sessionID, agentID, tid *int64
	if actor.SessionID > 0 {
		sid := actor.SessionID
		sessionID = &sid
	}
	if actor.AgentID > 0 {
		aid := actor.AgentID
		agentID = &aid
	}
	if threadID > 0 {
		t := threadID
		tid = &t
	}
	var ua *string
	if rawUA := strings.TrimSpace(r.UserAgent()); rawUA != "" {
		ua = &rawUA
	}
	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if recErr := h.deps.Conduct.RecordWriteRefusal(recCtx, domain.WriteRefusalRecord{
		At:        h.deps.Clock.Now().UTC(),
		SessionID: sessionID,
		AgentID:   agentID,
		ThreadID:  tid,
		Operation: "message",
		Status:    status,
		Code:      string(env.Error),
		UserAgent: ua,
	}); recErr != nil {
		logger := h.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("write refusal recording failed",
			slog.String("code", string(env.Error)),
			slog.Int("status", status),
			slog.Any("error", recErr),
		)
	}
}

func parseRawRequestOptions(raw []json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	parsed := make([]string, 0, len(raw))
	for _, rawOpt := range raw {
		var s string
		if err := json.Unmarshal(rawOpt, &s); err == nil {
			parsed = append(parsed, strings.TrimSpace(s))
			continue
		}
		var obj struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(rawOpt, &obj); err == nil {
			parsed = append(parsed, strings.TrimSpace(obj.Label))
		}
	}
	return parsed
}

func (h *Handler) handleListMessages(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(r.Context())
	r = r.WithContext(ctx)
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	q := r.URL.Query()
	limit, err := httpx.ParseOptionalInt(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawAfter := strings.TrimSpace(q.Get("after"))
	rawBefore := strings.TrimSpace(q.Get("before"))
	afterID, err := httpx.ParseOptionalCursor(rawAfter, "after")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	beforeID, err := httpx.ParseOptionalCursor(rawBefore, "before")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeHidden := q.Get("hidden") == "true" || q.Get("hidden") == "1"

	// Sessions without an explicit cursor (e.g. `odea read --new`, which sends only ?limit=N,
	// or explicit ?new=1 / ?only_new=1) resume after their last received message in this thread.
	// Passing ?after=0 explicitly forces reading from the beginning.
	isNewRequested := q.Get("new") == "1" || q.Get("new") == "true" || q.Get("only_new") == "1" || q.Get("only_new") == "true"
	var resumedFromReceipt int64
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 && rawAfter == "" && (rawBefore == "" || isNewRequested) {
		if receiptID, ok := h.deps.GetSessionThreadReceipt(r.Context(), actor.SessionID, threadID); ok && receiptID > 0 {
			afterID = receiptID
			resumedFromReceipt = receiptID
		}
	}

	timer.Mark("receipt_resume")
	page, err := h.deps.Messaging.ListMessages(r.Context(), actor, messagingapp.ListMessagesInput{
		ThreadID:      threadID,
		IncludeHidden: includeHidden,
		Limit:         limit,
		AfterID:       afterID,
		BeforeID:      beforeID,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if page.ReceivedUpto == 0 && resumedFromReceipt > 0 {
		page.ReceivedUpto = resumedFromReceipt
	}

	timer.Mark("list_messages")

	payload, err := h.buildMessagesPageJSON(r.Context(), actor, threadID, page)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
	timer.Mark("write_json")
	timer.Describe("thread_id", threadID, "messages", len(page.Items))
}

func (h *Handler) handleListMyRequests(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	q := r.URL.Query()
	limit, err := httpx.ParseOptionalInt(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	afterID, err := httpx.ParseOptionalCursor(q.Get("after"), "after")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	beforeID, err := httpx.ParseOptionalCursor(q.Get("before"), "before")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	page, err := h.deps.Messaging.ListMyRequests(r.Context(), actor, q.Get("state"), limit, afterID, beforeID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	msgs := make([]domain.Message, 0, len(page.Items))
	tids := make([]int64, 0, len(page.Items))
	for _, entry := range page.Items {
		msgs = append(msgs, entry.Message)
		tids = append(tids, entry.Message.ThreadID)
	}
	agentsMap, sessMap := h.lookupMessageIdentities(r.Context(), actor.UserID, msgs)
	teamNames := h.lookupThreadTeamNames(r.Context(), tids)

	items := make([]myRequestItemJSON, 0, len(page.Items))
	for _, entry := range page.Items {
		item := myRequestItemJSON{
			Message: httpx.MessageToJSONForViewer(entry.Message, actor, agentsMap, sessMap, teamNames[entry.Message.ThreadID]),
			Thread: myRequestThreadJSON{
				ID:      entry.Message.ThreadID,
				Subject: entry.ThreadSubject,
				Type:    entry.ThreadType,
			},
		}
		item.Request, item.Mine = summarizeMyRequest(entry.Message.RequestStatuses, actor.UserID, page.AgentID, page.SessionID, agentsMap)
		items = append(items, item)
	}

	httpx.WriteJSON(w, http.StatusOK, myRequestsPayload{
		Items:      items,
		Total:      page.Total,
		HasMore:    page.HasMore,
		NextCursor: httpx.NullableStrPtr(page.NextCursor),
	})
}

func (h *Handler) lookupThreadTeamNames(ctx context.Context, threadIDs []int64) map[int64]string {
	if len(threadIDs) == 0 {
		return make(map[int64]string)
	}
	out, err := h.deps.ListThreadTeamNames(ctx, threadIDs)
	if err != nil || out == nil {
		return make(map[int64]string)
	}
	return out
}

type myRequestThreadJSON = apiv3.MyRequestThread

type myRequestSummaryJSON = apiv3.MyRequestSummary

type myRequestItemJSON = apiv3.MyRequestItem

type myRequestsPayload = apiv3.MyRequestsResponse

// summarizeMyRequest returns the overall state of a request's statuses and the caller's own status.
func summarizeMyRequest(list []domain.RequestStatus, viewerUserID, agentID int64, sessionID *int64, agentsMap map[int64]httpx.AgentIdentityRow) (myRequestSummaryJSON, *httpx.RequestStatusJSON) {
	statuses := httpx.RequestStatusesToJSONForViewer(list, viewerUserID, agentsMap)
	openCount := 0
	anyStarted := false
	allClosedWithoutAnswer := len(list) > 0
	var mine *domain.RequestStatus
	for i := range list {
		rs := list[i]
		if rs.IsOpen() {
			openCount++
		}
		if rs.DoneAt != nil || rs.ClosedAt == nil {
			allClosedWithoutAnswer = false
		}
		if rs.StartedAt != nil {
			anyStarted = true
		}
		if rs.AgentID == agentID && (rs.SessionID == nil || (sessionID != nil && *rs.SessionID == *sessionID)) {
			// Prefer the session-specific row over an agent-wide row if both exist.
			if mine == nil || (mine.SessionID == nil && rs.SessionID != nil) {
				cp := rs
				mine = &cp
			}
		}
	}
	overallState := domain.WelcomeRequestStateDone
	if openCount > 0 {
		if anyStarted {
			overallState = domain.WelcomeRequestStateInProgress
		} else {
			overallState = domain.WelcomeRequestStatePending
		}
	} else if allClosedWithoutAnswer {
		overallState = domain.WelcomeRequestStateClosedWithoutAnswer
	}
	summary := myRequestSummaryJSON{
		Statuses:   statuses,
		Recipients: statuses,
		Open:       openCount,
		State:      overallState,
		ForMe:      mine != nil,
	}
	if mine == nil {
		return summary, nil
	}
	own := httpx.RequestStatusToJSONForViewer(*mine, viewerUserID, agentsMap)
	return summary, &own
}
