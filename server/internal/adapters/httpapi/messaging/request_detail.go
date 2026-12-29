package messaging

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

type requestDetailResponse = apiv3.RequestDetailResponse

type requestThreadResponse = apiv3.RequestThread

type requestIdentityResponse = apiv3.RequestIdentity

type requestAnswerResponse = apiv3.RequestAnswer

type requestRemovalResponse = apiv3.RequestRemoval

type requestStatusesResponse = apiv3.RequestStatuses

type requestStatusResponse = apiv3.RequestDetailStatus

// requestRow is the stored request and the identities around it.
type requestRow struct {
	threadID        int64
	threadSubject   string
	content         string
	summary         *string
	optionsRaw      []byte
	recommended     *int
	answerMode      apiv3.QuestionAnswerMode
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
	confidencesRaw  []byte
	stakes          string
	automatic       bool
}

func (h *Handler) HandleGetRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !h.requireMessagingService(w, r) {
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	row, err := h.loadRequestRow(r.Context(), messageID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.deps.LoadThreadForAction(r.Context(), actor, row.threadID, false); err != nil {
		var ref *domain.Refusal
		if errors.As(err, &ref) && (ref.Status == http.StatusNotFound || ref.Status == http.StatusForbidden) {
			httpx.WriteError(w, r, h.deps.Logger, requestNotFound(messageID))
			return
		}
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.checkRequestReadable(r.Context(), actor, row.threadID, messageID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	statuses, statusAgentIDs, recipientFacts, err := h.loadRequestStatuses(r.Context(), messageID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	detail := buildRequestDetail(actor, messageID, row, statuses, recipientFacts)
	namer := h.reads().AgentNamerFor(r.Context(), actor.UserID, requestAgentIDs(row, statusAgentIDs)...)
	httpx.WriteJSON(w, http.StatusOK, maskRequestDetail(detail, row.authorID, row.answeredByID, statusAgentIDs, namer))
}

func requestNotFound(messageID int64) error {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Request %d was not found.", messageID),
		"Verify the request message identifier.",
	)
}

func (h *Handler) loadRequestRow(ctx context.Context, messageID int64) (requestRow, error) {
	raw, err := h.deps.Messaging.GetRequestDetailRow(ctx, messageID)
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
		answerMode:      raw.AnswerMode,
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
		confidencesRaw:  raw.ConfidencesRaw,
		stakes:          raw.Stakes,
		automatic:       raw.IsAutomaticAnswer,
	}, nil
}

// checkRequestReadable hides a request that predates a history-less entry of
// the calling session into the thread, failing closed on repository errors.
func (h *Handler) checkRequestReadable(ctx context.Context, actor domain.Actor, threadID, messageID int64) error {
	if actor.Kind != domain.ActorSession || actor.AgentID <= 0 {
		return nil
	}
	readsFrom, err := h.deps.Messaging.GetRequestParticipantReadsFrom(ctx, threadID, actor.AgentID, actor.SessionID)
	if err != nil {
		return err
	}
	if messageID < readsFrom {
		return requestNotFound(messageID)
	}
	return nil
}

func (h *Handler) loadRequestStatuses(ctx context.Context, messageID int64) (requestStatusesResponse, []int64, []domain.QuestionRecipientFact, error) {
	out := requestStatusesResponse{Statuses: []requestStatusResponse{}}
	rows, err := h.deps.Messaging.ListRequestStatusRows(ctx, messageID)
	if err != nil {
		return out, nil, nil, err
	}
	lines := make([]string, 0, len(rows))
	agentIDs := make([]int64, 0, len(rows))
	facts := make([]domain.QuestionRecipientFact, 0, len(rows))
	for _, r := range rows {
		state := requestRecipientState(r.ReceivedAt, r.StartedAt, r.DoneAt, r.ClosedAt)
		if state != domain.WelcomeRequestStateDone && state != domain.WelcomeRequestStateClosedWithoutAnswer {
			out.Open++
		}
		recipient := r.Name + "@" + r.Mach
		if r.Code != "" {
			recipient += "#" + r.Code
		}
		line := httpx.FormatRequestStatusLine(recipient, string(state), r.EtaMinutes, r.Result)
		lines = append(lines, line)
		var ansOpts []int
		if len(r.AnswerOptionsRaw) > 0 {
			_ = json.Unmarshal(r.AnswerOptionsRaw, &ansOpts)
		}
		var closedCause *domain.RequestClosedCause
		if r.ClosedCause != "" {
			c := domain.RequestClosedCause(r.ClosedCause)
			closedCause = &c
		}
		out.Statuses = append(out.Statuses, requestStatusResponse{
			AnswerOptions: ansOpts,
			AnswerText:    r.AnswerText,
			AnsweredAt:    httpx.OptionalTimeString(r.AnsweredAt),
			ClosedAt:      httpx.OptionalTimeString(r.ClosedAt),
			ClosedCause:   closedCause,
			DoneAt:        httpx.OptionalTimeString(r.DoneAt),
			EtaMinutes:    r.EtaMinutes,
			LeftAt:        httpx.OptionalTimeString(r.LeftAt),
			Line:          line,
			ReceivedAt:    httpx.OptionalTimeString(r.ReceivedAt),
			Recipient:     recipient,
			Result:        r.Result,
			StartedAt:     httpx.OptionalTimeString(r.StartedAt),
			State:         state,
		})
		agentIDs = append(agentIDs, r.AgentID)
		resultStr := ""
		if r.Result != nil {
			resultStr = *r.Result
		}
		ansText := ""
		if r.AnswerText != nil {
			ansText = *r.AnswerText
		}
		facts = append(facts, domain.QuestionRecipientFact{
			AgentID:       r.AgentID,
			UserID:        r.UserID,
			AgentName:     r.Name,
			DisplayName:   r.DisplayName,
			AgentType:     r.AgentType,
			DoneAt:        r.DoneAt,
			Result:        resultStr,
			AnswerOptions: ansOpts,
			AnswerText:    ansText,
			AnsweredAt:    r.AnsweredAt,
			LeftAt:        r.LeftAt,
		})
	}
	out.Recipients = out.Statuses
	out.Text = strings.Join(lines, "\n")
	return out, agentIDs, facts, nil
}

func requestRecipientState(receivedAt, startedAt, doneAt, closedAt *time.Time) domain.WelcomeRequestState {
	switch {
	case doneAt != nil:
		return domain.WelcomeRequestStateDone
	case closedAt != nil:
		return domain.WelcomeRequestStateClosedWithoutAnswer
	case startedAt != nil:
		return domain.WelcomeRequestStateInProgress
	case receivedAt != nil:
		return domain.WelcomeRequestStateReceived
	}
	return domain.WelcomeRequestStatePending
}

func buildRequestDetail(actor domain.Actor, messageID int64, q requestRow, statuses requestStatusesResponse, recipientFacts []domain.QuestionRecipientFact) requestDetailResponse {
	var msgAnswerOpts []int
	if len(q.answerOptsRaw) > 0 {
		_ = json.Unmarshal(q.answerOptsRaw, &msgAnswerOpts)
	}
	msgAnswerText := ""
	if q.answerText != nil {
		msgAnswerText = *q.answerText
	}
	var answeredByPtr *int64
	if q.answeredByID > 0 {
		id := q.answeredByID
		answeredByPtr = &id
	}
	answerState := domain.BuildQuestionAnswerState(
		q.answerMode,
		q.answeredAt,
		answeredByPtr,
		msgAnswerOpts,
		msgAnswerText,
		q.automatic,
		actor.Kind == domain.ActorOperator,
		recipientFacts,
	)
	var answerMode apiv3.QuestionAnswerMode
	if q.answerMode == apiv3.QuestionAnswerModeEach || answerState != nil {
		answerMode = q.answerMode.Effective()
	}
	return requestDetailResponse{
		Answer:      buildRequestAnswer(actor, q),
		AnswerMode:  answerMode,
		AnswerState: answerState,
		Author:      requestIdentity(q.authorName, q.authorMach, q.authorType, q.authorCode, q.authorRole),
		Confidences: decodeConfidences(q.confidencesRaw),
		Content:     q.content,
		CreatedAt:   q.createdAt.UTC().Format(time.RFC3339Nano),
		ID:          messageID,
		Options:     parseRequestOptions(q.optionsRaw),
		Recommended: q.recommended,
		Removal:     buildRequestRemoval(q),
		Request:     statuses,
		Stakes:      apiv3.CardStakes(q.stakes),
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

func buildRequestAnswer(actor domain.Actor, q requestRow) *requestAnswerResponse {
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
		AnsweredBy: requestIdentity(q.answeredByName, q.answeredByMach, q.answeredByType, q.answeredByCode, q.answeredByRole),
		Automatic:  domain.AutomaticField(actor, q.automatic),
		Options:    opts,
	}
	text := ""
	if q.answerText != nil {
		text = *q.answerText
	}
	// The person sees the automatic mark in the field; anyone else reads the
	// answer as automatic in its text, since the field is not theirs.
	if q.automatic && actor.Kind != domain.ActorOperator {
		ans.Body = domain.AutomaticAnswerBody(parseRequestOptions(q.optionsRaw), opts, text)
	} else {
		ans.Body = text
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
	case agentType != nil && *agentType == "human":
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

// requestAgentIDs: the agents a request detail names.
func requestAgentIDs(q requestRow, statusAgentIDs []int64) []int64 {
	out := make([]int64, 0, len(statusAgentIDs)+2)
	if q.authorID > 0 {
		out = append(out, q.authorID)
	}
	if q.answeredByID > 0 {
		out = append(out, q.answeredByID)
	}
	return append(out, statusAgentIDs...)
}

// maskRequestDetail (pure): the request as the viewer may read it — the author, the
// recipients and the author of the answer shown by their public name when they belong to
// someone else (no machine, no session).
func maskRequestDetail(d requestDetailResponse, authorID, answeredByID int64, statusAgentIDs []int64, name httpx.AgentNamer) requestDetailResponse {
	d.Author = maskRequestIdentity(d.Author, authorID, name)
	if d.Answer != nil {
		a := *d.Answer
		a.AnsweredBy = maskRequestIdentity(a.AnsweredBy, answeredByID, name)
		d.Answer = &a
	}
	d.Request = maskRequestStatuses(d.Request, statusAgentIDs, name)
	return d
}

func maskRequestIdentity(id *requestIdentityResponse, agentID int64, name httpx.AgentNamer) *requestIdentityResponse {
	if id == nil {
		return nil
	}
	shown := name(agentID, id.Handle)
	if shown == id.Handle {
		return id
	}
	out := *id
	out.Handle, out.Name, out.SessionCode, out.SessionRole = shown, shown, nil, nil
	return &out
}

func maskRequestStatuses(s requestStatusesResponse, statusAgentIDs []int64, name httpx.AgentNamer) requestStatusesResponse {
	masked := make([]requestStatusResponse, len(s.Statuses))
	lines := make([]string, len(s.Statuses))
	for i, st := range s.Statuses {
		var aid int64
		if i < len(statusAgentIDs) {
			aid = statusAgentIDs[i]
		}
		if shown := name(aid, st.Recipient); shown != st.Recipient {
			st.Recipient = shown
			st.Line = httpx.FormatRequestStatusLine(shown, string(st.State), st.EtaMinutes, st.Result)
		}
		masked[i], lines[i] = st, st.Line
	}
	s.Statuses, s.Recipients = masked, masked
	s.Text = strings.Join(lines, "\n")
	return s
}
