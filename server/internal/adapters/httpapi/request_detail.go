package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// requestDetailResponse is one request with its recipients and answer. Fields
// follow the sorted JSON names, the order the former map encoder used.
type requestDetailResponse struct {
	Answer      *requestAnswerResponse   `json:"answer"`
	Author      *requestIdentityResponse `json:"author"`
	Content     string                   `json:"content"`
	CreatedAt   string                   `json:"created_at"`
	ID          int64                    `json:"id"`
	Options     []string                 `json:"options"`
	Recommended *int                     `json:"recommended"`
	Removal     *requestRemovalResponse  `json:"removal"`
	Request     requestStatusesResponse  `json:"request"`
	Summary     *string                  `json:"summary"`
	Text        string                   `json:"text"`
	Thread      requestThreadResponse    `json:"thread"`
	ThreadID    int64                    `json:"thread_id"`
}

type requestThreadResponse struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// requestIdentityResponse is an agent identity as a request shows it.
type requestIdentityResponse struct {
	AgentType   *string `json:"agent_type,omitempty"`
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	SessionCode *string `json:"session_code"`
	SessionRole *string `json:"session_role"`
	agentID     int64
}

type requestAnswerResponse struct {
	AnsweredAt string                   `json:"answered_at"`
	AnsweredBy *requestIdentityResponse `json:"answered_by"`
	Body       string                   `json:"body"`
	Options    []int                    `json:"options"`
}

type requestRemovalResponse struct {
	Reason    string `json:"reason"`
	RemovedAt string `json:"removed_at"`
}

// requestStatusesResponse lists the recipients twice, as statuses and as
// recipients, for older and newer readers.
type requestStatusesResponse struct {
	Open       int                     `json:"open"`
	Recipients []requestStatusResponse `json:"recipients"`
	Statuses   []requestStatusResponse `json:"statuses"`
	Text       string                  `json:"text"`
}

type requestStatusResponse struct {
	DoneAt     *string                    `json:"done_at"`
	EtaMinutes *int                       `json:"eta_minutes"`
	Line       string                     `json:"line"`
	ReceivedAt *string                    `json:"received_at"`
	Recipient  string                     `json:"recipient"`
	Result     *string                    `json:"result"`
	StartedAt  *string                    `json:"started_at"`
	State      domain.WelcomeRequestState `json:"state"`
	agentID    int64
}

// requestRow is the stored request and the identities around it.
type requestRow struct {
	threadID        int64
	threadSubject   string
	content         string
	summary         *string
	optionsRaw      []byte
	recommended     *int
	answerOptsRaw   []byte
	answerText      *string
	answeredAt      *time.Time
	answeredByName  *string
	answeredByMach  *string
	withdrawnReason *string
	withdrawnAt     *time.Time
	createdAt       time.Time
	authorName      *string
	authorMach      *string
	authorType      *string
	authorCode      *string
	authorRole      *string
	answeredByType  *string
	answeredByCode  *string
	answeredByRole  *string
	authorID        int64
	answeredByID    int64
}

func (rt *Router) handleGetRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !rt.requireMessagingService(w, r) {
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	row, err := rt.loadRequestRow(r.Context(), messageID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, row.threadID, false); err != nil {
		var ref *domain.Refusal
		if errors.As(err, &ref) && (ref.Status == http.StatusNotFound || ref.Status == http.StatusForbidden) {
			httpx.WriteError(w, r, rt.deps.Logger, requestNotFound(messageID))
			return
		}
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.checkRequestReadable(r.Context(), actor, row.threadID, messageID); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	statuses, err := rt.loadRequestStatuses(r.Context(), messageID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	detail := buildRequestDetail(messageID, row, statuses)
	namer := rt.reads().AgentNamerFor(r.Context(), actor.UserID, requestAgentIDs(detail)...)
	httpx.WriteJSON(w, http.StatusOK, maskRequestDetail(detail, namer))
}

func requestNotFound(messageID int64) error {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Request %d was not found.", messageID),
		"Verify the request message identifier.",
	)
}

func (rt *Router) loadRequestRow(ctx context.Context, messageID int64) (requestRow, error) {
	raw, err := rt.deps.Messaging.GetRequestDetailRow(ctx, messageID)
	if errors.Is(err, domain.ErrNotFound) {
		return requestRow{}, requestNotFound(messageID)
	}
	if err != nil {
		return requestRow{}, err
	}
	return requestRow{
		threadID:        raw.ThreadID,
		threadSubject:   raw.ThreadSubject,
		content:         raw.Content,
		summary:         raw.Summary,
		optionsRaw:      raw.OptionsRaw,
		recommended:     raw.Recommended,
		answerOptsRaw:   raw.AnswerOptsRaw,
		answerText:      raw.AnswerText,
		answeredAt:      raw.AnsweredAt,
		answeredByName:  raw.AnsweredByName,
		answeredByMach:  raw.AnsweredByMach,
		withdrawnReason: raw.WithdrawnReason,
		withdrawnAt:     raw.WithdrawnAt,
		createdAt:       raw.CreatedAt,
		authorName:      raw.AuthorName,
		authorMach:      raw.AuthorMach,
		authorType:      raw.AuthorType,
		authorCode:      raw.AuthorCode,
		authorRole:      raw.AuthorRole,
		answeredByType:  raw.AnsweredByType,
		answeredByCode:  raw.AnsweredByCode,
		answeredByRole:  raw.AnsweredByRole,
		authorID:        raw.AuthorID,
		answeredByID:    raw.AnsweredByID,
	}, nil
}

// checkRequestReadable hides a request that predates a history-less entry of
// the calling session into the thread, failing closed on repository errors.
func (rt *Router) checkRequestReadable(ctx context.Context, actor domain.Actor, threadID, messageID int64) error {
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return nil
	}
	readsFrom, err := rt.deps.Messaging.GetRequestParticipantReadsFrom(ctx, threadID, actor.AgentID, actor.SessionID)
	if err != nil {
		return err
	}
	if messageID < readsFrom {
		return requestNotFound(messageID)
	}
	return nil
}

func (rt *Router) loadRequestStatuses(ctx context.Context, messageID int64) (requestStatusesResponse, error) {
	out := requestStatusesResponse{Statuses: []requestStatusResponse{}}
	rows, err := rt.deps.Messaging.ListRequestStatusRows(ctx, messageID)
	if err != nil {
		return out, err
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		state := requestRecipientState(r.ReceivedAt, r.StartedAt, r.DoneAt)
		if state != "done" {
			out.Open++
		}
		recipient := r.Name + "@" + r.Mach
		if r.Code != "" {
			recipient += "#" + r.Code
		}
		line := formatRequestStatusLine(recipient, string(state), r.EtaMinutes, r.Result)
		lines = append(lines, line)
		out.Statuses = append(out.Statuses, requestStatusResponse{
			DoneAt:     httpx.OptionalTimeString(r.DoneAt),
			EtaMinutes: r.EtaMinutes,
			Line:       line,
			ReceivedAt: httpx.OptionalTimeString(r.ReceivedAt),
			Recipient:  recipient,
			Result:     r.Result,
			StartedAt:  httpx.OptionalTimeString(r.StartedAt),
			State:      state,
			agentID:    r.AgentID,
		})
	}
	out.Recipients = out.Statuses
	out.Text = strings.Join(lines, "\n")
	return out, nil
}

func requestRecipientState(receivedAt, startedAt, doneAt *time.Time) domain.WelcomeRequestState {
	switch {
	case doneAt != nil:
		return domain.WelcomeRequestStateDone
	case startedAt != nil:
		return domain.WelcomeRequestStateInProgress
	case receivedAt != nil:
		return domain.WelcomeRequestStateReceived
	}
	return domain.WelcomeRequestStatePending
}

func buildRequestDetail(messageID int64, q requestRow, statuses requestStatusesResponse) requestDetailResponse {
	return requestDetailResponse{
		Answer:      buildRequestAnswer(q),
		Author:      withAgentID(requestIdentity(q.authorName, q.authorMach, q.authorType, q.authorCode, q.authorRole), q.authorID),
		Content:     q.content,
		CreatedAt:   q.createdAt.UTC().Format(time.RFC3339Nano),
		ID:          messageID,
		Options:     parseRequestOptions(q.optionsRaw),
		Recommended: q.recommended,
		Removal:     buildRequestRemoval(q),
		Request:     statuses,
		Summary:     q.summary,
		Text:        q.content,
		Thread:      requestThreadResponse{ID: q.threadID, Subject: q.threadSubject},
		ThreadID:    q.threadID,
	}
}

// parseRequestOptions reads the stored options, either plain strings or
// objects; unreadable options are absent.
func parseRequestOptions(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var parsed []string
	if err := json.Unmarshal(raw, &parsed); err == nil {
		return parsed
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(raw, &rawItems); err == nil {
		return parseRawRequestOptions(rawItems)
	}
	return nil
}

func buildRequestAnswer(q requestRow) *requestAnswerResponse {
	if q.answeredAt == nil {
		return nil
	}
	opts := []int{}
	if len(q.answerOptsRaw) > 0 {
		var parsed []int
		// A malformed array keeps whatever was decoded before the error.
		_ = json.Unmarshal(q.answerOptsRaw, &parsed)
		if parsed != nil {
			opts = parsed
		}
	}
	ans := &requestAnswerResponse{
		AnsweredAt: q.answeredAt.UTC().Format(time.RFC3339Nano),
		AnsweredBy: withAgentID(requestIdentity(q.answeredByName, q.answeredByMach, q.answeredByType, q.answeredByCode, q.answeredByRole), q.answeredByID),
		Options:    opts,
	}
	if q.answerText != nil {
		ans.Body = *q.answerText
	}
	return ans
}

func buildRequestRemoval(q requestRow) *requestRemovalResponse {
	if q.withdrawnAt == nil {
		return nil
	}
	out := &requestRemovalResponse{RemovedAt: q.withdrawnAt.UTC().Format(time.RFC3339Nano)}
	if q.withdrawnReason != nil {
		out.Reason = *q.withdrawnReason
	}
	return out
}

// requestIdentity renders an agent identity carrying the handle, session code
// and session role, or nil when the agent is unknown. Human agents live under
// the @odea pseudo-machine.
func requestIdentity(name, machine, agentType, code, role *string) *requestIdentityResponse {
	if name == nil {
		return nil
	}
	handle := *name
	switch {
	case agentType != nil && (*agentType == "human" || *agentType == "humain"):
		handle = domain.FormatHumanHandle(*name)
	case machine != nil:
		handle += "@" + *machine
	}
	out := &requestIdentityResponse{AgentType: agentType, Handle: handle, Name: *name}
	if code != nil && *code != "" {
		out.SessionCode = code
	}
	if role != nil && *role != "" {
		out.SessionRole = role
	}
	return out
}

func withAgentID(id *requestIdentityResponse, agentID int64) *requestIdentityResponse {
	if id != nil {
		id.agentID = agentID
	}
	return id
}

// requestAgentIDs: the agents a request detail names.
func requestAgentIDs(d requestDetailResponse) []int64 {
	var out []int64
	if d.Author != nil {
		out = append(out, d.Author.agentID)
	}
	if d.Answer != nil && d.Answer.AnsweredBy != nil {
		out = append(out, d.Answer.AnsweredBy.agentID)
	}
	for _, s := range d.Request.Statuses {
		out = append(out, s.agentID)
	}
	return out
}

// maskRequestDetail (pure): the request as the viewer may read it — the author, the
// recipients and the author of the answer shown by their public name when they belong to
// someone else (no machine, no session).
func maskRequestDetail(d requestDetailResponse, name httpx.AgentNamer) requestDetailResponse {
	d.Author = maskRequestIdentity(d.Author, name)
	if d.Answer != nil {
		a := *d.Answer
		a.AnsweredBy = maskRequestIdentity(a.AnsweredBy, name)
		d.Answer = &a
	}
	d.Request = maskRequestStatuses(d.Request, name)
	return d
}

func maskRequestIdentity(id *requestIdentityResponse, name httpx.AgentNamer) *requestIdentityResponse {
	if id == nil {
		return nil
	}
	shown := name(id.agentID, id.Handle)
	if shown == id.Handle {
		return id
	}
	out := *id
	out.Handle, out.Name, out.SessionCode, out.SessionRole = shown, shown, nil, nil
	return &out
}

func maskRequestStatuses(s requestStatusesResponse, name httpx.AgentNamer) requestStatusesResponse {
	masked := make([]requestStatusResponse, len(s.Statuses))
	lines := make([]string, len(s.Statuses))
	for i, st := range s.Statuses {
		if shown := name(st.agentID, st.Recipient); shown != st.Recipient {
			st.Recipient = shown
			st.Line = formatRequestStatusLine(shown, string(st.State), st.EtaMinutes, st.Result)
		}
		masked[i], lines[i] = st, st.Line
	}
	s.Statuses, s.Recipients = masked, masked
	s.Text = strings.Join(lines, "\n")
	return s
}
