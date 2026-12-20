package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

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
	actor, _ := ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if err := rt.requireDB(); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	messageID, err := parsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	row, err := rt.loadRequestRow(r.Context(), messageID)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, row.threadID, false); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.checkRequestReadable(r.Context(), actor, row.threadID, messageID); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	statuses, err := rt.loadRequestStatuses(r.Context(), messageID)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	detail := buildRequestDetail(messageID, row, statuses)
	namer := rt.agentNamerFor(r.Context(), actor.UserID, requestAgentIDs(detail)...)
	WriteJSON(w, http.StatusOK, maskRequestDetail(detail, namer))
}

func (rt *Router) loadRequestRow(ctx context.Context, messageID int64) (requestRow, error) {
	var q requestRow
	err := rt.deps.DB.QueryRow(ctx, `
		SELECT m.thread_id, t.subject, m.content, m.summary, m.options, m.recommended,
		       m.answer_options, m.answer_text, m.answered_at, aa.name, am.name,
		       m.withdrawn_reason, m.withdrawn_at, m.created_at,
		       au.name, aum.name,
		       au.agent_type, aus.code, aus.role,
		       aa.agent_type, ans.code, ans.role,
		       COALESCE(au.id, 0), COALESCE(aa.id, 0)
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		LEFT JOIN agents au ON au.id = m.author_agent
		LEFT JOIN machines aum ON aum.id = au.machine_id
		LEFT JOIN sessions aus ON aus.id = m.author_session
		LEFT JOIN agents aa ON aa.id = m.answered_by
		LEFT JOIN machines am ON am.id = aa.machine_id
		LEFT JOIN LATERAL (
			SELECT s.code, s.role
			FROM request_statuses rs
			JOIN sessions s ON s.id = rs.session_id
			WHERE rs.message_id = m.id AND rs.agent_id = m.answered_by
			ORDER BY rs.done_at DESC NULLS LAST, rs.id DESC
			LIMIT 1
		) ans ON TRUE
		WHERE m.id = $1 AND m.kind = 'request'
	`, messageID).Scan(
		&q.threadID, &q.threadSubject, &q.content, &q.summary, &q.optionsRaw, &q.recommended,
		&q.answerOptsRaw, &q.answerText, &q.answeredAt, &q.answeredByName, &q.answeredByMach,
		&q.withdrawnReason, &q.withdrawnAt, &q.createdAt,
		&q.authorName, &q.authorMach,
		&q.authorType, &q.authorCode, &q.authorRole,
		&q.answeredByType, &q.answeredByCode, &q.answeredByRole,
		&q.authorID, &q.answeredByID,
	)
	if isNoRows(err) {
		return q, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Request %d was not found.", messageID),
			"Verify the request message identifier.",
		)
	}
	if err != nil {
		return q, fmt.Errorf("load request %d: %w", messageID, err)
	}
	return q, nil
}

// checkRequestReadable hides a request that predates a history-less entry of
// the calling session into the thread.
func (rt *Router) checkRequestReadable(ctx context.Context, actor domain.Actor, threadID, messageID int64) error {
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return nil
	}
	var readsFrom int64
	err := rt.deps.DB.QueryRow(ctx, `
		SELECT COALESCE(MIN(reads_from), 0)
		FROM thread_participants
		WHERE thread_id = $1 AND agent_id = $2
		  AND (session_id IS NULL OR session_id = $3)
	`, threadID, actor.AgentID, actor.SessionID).Scan(&readsFrom)
	if err == nil && messageID < readsFrom {
		return domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Request %d predates your history-less entry into thread %d: it cannot be read.", messageID, threadID),
			"A participant of the thread can invite you with history.",
		)
	}
	return nil
}

func (rt *Router) loadRequestStatuses(ctx context.Context, messageID int64) (requestStatusesResponse, error) {
	out := requestStatusesResponse{Statuses: []requestStatusResponse{}}
	rows, err := rt.deps.DB.Query(ctx, `
		SELECT rs.received_at, rs.started_at, rs.done_at, rs.eta_minutes, rs.result, a.name, m.name, COALESCE(rsess.code, ''), rs.agent_id
		FROM request_statuses rs
		JOIN agents a ON a.id = rs.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions rsess ON rsess.id = rs.session_id
		WHERE rs.message_id = $1
		ORDER BY rs.id ASC
	`, messageID)
	if err != nil {
		return out, fmt.Errorf("load request statuses %d: %w", messageID, err)
	}
	defer rows.Close()
	lines := make([]string, 0)
	for rows.Next() {
		var (
			receivedAt, startedAt, doneAt *time.Time
			etaMin                        *int
			result                        *string
			name, mach, code              string
			agentID                       int64
		)
		if err := rows.Scan(&receivedAt, &startedAt, &doneAt, &etaMin, &result, &name, &mach, &code, &agentID); err != nil {
			return out, fmt.Errorf("scan request status: %w", err)
		}
		state := requestRecipientState(receivedAt, startedAt, doneAt)
		if state != "done" {
			out.Open++
		}
		recipient := name + "@" + mach
		if code != "" {
			recipient += "#" + code
		}
		line := formatRequestStatusLine(recipient, string(state), etaMin, result)
		lines = append(lines, line)
		out.Statuses = append(out.Statuses, requestStatusResponse{
			DoneAt:     optionalTimeString(doneAt),
			EtaMinutes: etaMin,
			Line:       line,
			ReceivedAt: optionalTimeString(receivedAt),
			Recipient:  recipient,
			Result:     result,
			StartedAt:  optionalTimeString(startedAt),
			State:      state,
			agentID:    agentID,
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
func maskRequestDetail(d requestDetailResponse, name agentNamer) requestDetailResponse {
	d.Author = maskRequestIdentity(d.Author, name)
	if d.Answer != nil {
		a := *d.Answer
		a.AnsweredBy = maskRequestIdentity(a.AnsweredBy, name)
		d.Answer = &a
	}
	d.Request = maskRequestStatuses(d.Request, name)
	return d
}

func maskRequestIdentity(id *requestIdentityResponse, name agentNamer) *requestIdentityResponse {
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

func maskRequestStatuses(s requestStatusesResponse, name agentNamer) requestStatusesResponse {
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
