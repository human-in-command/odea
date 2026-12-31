package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleSendBreadcrumb(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body arianeBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.SendBreadcrumb(r.Context(), actor, messagingapp.SendBreadcrumbInput{
		To:       body.To,
		ThreadID: body.ThreadID,
		Line:     body.Line,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	toVal := h.reads().MaskAgentHandleForViewer(r.Context(), actor.UserID, res.Breadcrumb.ToAgent, res.ToHandle)
	httpx.WriteJSON(w, http.StatusCreated, sendBreadcrumbPayload{
		ID:        res.Breadcrumb.ID,
		Kind:      domain.BreadcrumbKind(res.Breadcrumb.Kind),
		Line:      res.Breadcrumb.Line,
		ThreadID:  res.Breadcrumb.ThreadID,
		To:        toVal,
		CreatedAt: res.Breadcrumb.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleWithdrawRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body requestRemovalBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Messaging.WithdrawRequest(r.Context(), actor, messageID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, withdrawPayload{
		RequestID: res.RequestID,
		ThreadID:  res.ThreadID,
		Withdrawal: withdrawalJSON{
			Reason:      res.Reason,
			WithdrawnAt: res.WithdrawnAt.UTC().Format(time.RFC3339Nano),
			WithdrawnBy: res.WithdrawnBy,
		},
		SystemMessageID: res.SystemMessageID,
	})
}

func (h *Handler) handlePostMessage(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		h.recordWriteRefusal(r.Context(), r, actor, 0, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	var in messagingapp.PostMessageInput
	in.ThreadID = threadID

	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/plain") {
		limited := http.MaxBytesReader(w, r.Body, httpx.DefaultMaxJSONBytes)
		raw, err := io.ReadAll(limited)
		if err != nil {
			readErr := domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Failed to read plain-text message body.",
				"Send valid UTF-8 text.",
			).WithCause(err)
			h.recordWriteRefusal(r.Context(), r, actor, threadID, readErr)
			httpx.WriteError(w, r, h.deps.Logger, readErr)
			return
		}
		in.Content = string(raw)
		if domain.HoldsNUL(in.Content) {
			nulErr := domain.NULTextRefusal("content")
			h.recordWriteRefusal(r.Context(), r, actor, threadID, nulErr)
			httpx.WriteError(w, r, h.deps.Logger, nulErr)
			return
		}
	} else {
		var body postMessageBody
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			h.recordWriteRefusal(r.Context(), r, actor, threadID, err)
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		in.Content = body.Content
		in.Summary = body.Summary
		in.ReplyTo = body.ReplyTo.Value
		in.ReplyToSet = body.ReplyTo.Set
		in.Files = body.Files
		if body.Request != nil {
			in.IsRequest = true
			in.RequestRecipients = body.Request.Recipients
			in.Question = body.Request.Question
			in.Announcement = body.Request.Announcement
			in.AnswerMode = body.Request.AnswerMode
			in.Urgency = body.Request.Urgency
			in.ExpiresIn = body.Request.ExpiresIn
			in.Options = domain.ParseRequestOptionItems(body.Request.Options)
			in.Recommended = body.Request.Recommended
			in.Confidence = body.Request.Confidence
			in.Stakes = body.Request.Stakes
			in.Replaces = body.Request.Replaces
			in.Additional = body.Request.Additional
			in.Confirm = body.Request.Confirm
		} else if len(body.Recipients) > 0 {
			in.IsRequest = true
			in.RequestRecipients = body.Recipients
		}
	}

	msg, err := h.deps.Messaging.PostMessage(r.Context(), actor, in)
	if err != nil {
		h.recordWriteRefusal(r.Context(), r, actor, threadID, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	msgJSON := h.singleMessageToJSONForViewer(r.Context(), msg, actor)
	if in.Announcement && msgJSON.Request != nil {
		msgJSON.Request.Announcement = &httpx.AnnouncementOpenJSON{
			State:  "open",
			TeamID: msg.TeamID,
		}
	}
	pendingDelivery := msg.PendingDelivery
	if pendingDelivery == nil {
		pendingDelivery = []string{}
	}
	resp := postMessagePayload{
		Message:          msgJSON,
		RecipientsStatus: h.recipientsStatusToJSONForViewer(r.Context(), msg.RecipientsStatus, actor.UserID),
		Reminders:        conductRemindersToJSON(h.withAgentNews(r, actor, msg.Reminders)),
		PendingDelivery:  pendingDelivery,
		UnwokenNote:      msg.UnwokenNote,
		SessionRedirects: domainRedirectsToV3(msg.SessionRedirects),
	}
	if msg.PendingDeliveryTotal > 0 {
		resp.PendingDeliveryNote = fmt.Sprintf(
			"%d message(s) in this thread have not reached you yet: your deliverer will deliver them shortly.",
			msg.PendingDeliveryTotal,
		)
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

func (h *Handler) singleMessageToJSONForViewer(ctx context.Context, msg domain.Message, actor domain.Actor) httpx.MessageJSON {
	var aIDs []int64
	var sIDs []int64
	if msg.AuthorAgent != nil && *msg.AuthorAgent > 0 {
		aIDs = append(aIDs, *msg.AuthorAgent)
	}
	if msg.AuthorSession != nil && *msg.AuthorSession > 0 {
		sIDs = append(sIDs, *msg.AuthorSession)
	}
	for _, st := range msg.RequestStatuses {
		if st.AgentID > 0 {
			aIDs = append(aIDs, st.AgentID)
		}
	}
	var aMap map[int64]httpx.AgentIdentityRow
	var sMap map[int64]httpx.SessionRuntimeRow
	if h.deps.DBReady && len(aIDs) > 0 {
		aMap, sMap = h.reads().LookupAgentIdentities(ctx, actor.UserID, aIDs, sIDs)
	}
	return httpx.MessageToJSONForViewer(msg, actor, aMap, sMap, "")
}

func (h *Handler) recipientsStatusToJSONForViewer(ctx context.Context, list []domain.RecipientStatus, viewerUserID int64) []recipientStatusJSON {
	if len(list) == 0 {
		return []recipientStatusJSON{}
	}
	var ids []int64
	for _, r := range list {
		if r.AgentID > 0 {
			ids = append(ids, r.AgentID)
		}
	}
	var idents map[int64]httpx.AgentIdentityRow
	if h.deps.DBReady && len(ids) > 0 {
		idents, _ = h.reads().LookupAgentIdentities(ctx, viewerUserID, ids, nil)
	}
	out := make([]recipientStatusJSON, 0, len(list))
	for _, r := range list {
		handle := r.Handle
		sessionCode := r.SessionCode
		line := r.Line
		if r.AgentID > 0 {
			if ident, ok := idents[r.AgentID]; ok && httpx.IsForeignOwner(viewerUserID, ident.OwnerUserID) && !httpx.IsHumanAgentType(ident.AgentType) && !httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
				handle = ident.PublicNameForForeign()
				sessionCode = nil
				if ident.Machine != "" {
					line = strings.ReplaceAll(line, ident.Machine, "remote host")
				}
			}
		}
		out = append(out, recipientStatusJSON{
			Handle:            handle,
			SessionCode:       sessionCode,
			State:             domain.SessionState(r.State),
			Live:              r.Live,
			Line:              line,
			SessionsOpen:      r.SessionsOpen,
			SessionsListening: r.SessionsListening,
			LastSeenAt:        httpx.NullableTimeStr(r.LastSeenAt),
		})
	}
	return out
}

// withAgentNews adds the announcements the writing session has not received yet to
// its reminders. The message is already posted: a failure here is only logged.
func (h *Handler) withAgentNews(r *http.Request, actor domain.Actor, reminders []domain.ConductReminder) []domain.ConductReminder {
	news, err := h.deps.ClaimAgentNews(r.Context(), actor)
	if err != nil && h.deps.Logger != nil {
		h.deps.Logger.Warn("agent news not delivered", slog.Any("error", err))
	}
	return domain.WithAgentNews(reminders, news)
}

func conductRemindersToJSON(list []domain.ConductReminder) []conductReminderJSON {
	out := make([]conductReminderJSON, 0, len(list))
	for _, r := range list {
		out = append(out, conductReminderJSON{
			Rule: string(r.Rule),
			Line: r.Line,
		})
	}
	return out
}

func (h *Handler) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		h.recordWriteRefusal(r.Context(), r, actor, 0, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Content     string            `json:"content"`
		Summary     string            `json:"summary"`
		ReplyTo     *int64            `json:"reply_to"`
		Recipients  []string          `json:"recipients"`
		To          []string          `json:"to"`
		Options     []json.RawMessage `json:"options"`
		Recommended *int              `json:"recommended"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		h.recordWriteRefusal(r.Context(), r, actor, threadID, err)
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	recipients := body.Recipients
	if len(recipients) == 0 {
		recipients = body.To
	}
	h.createRequest(w, r, actor, threadID, body.Content, body.Summary, body.ReplyTo, recipients, body.Options, body.Recommended)
}

func (h *Handler) handleUICreateRequest(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		h.recordWriteRefusal(request.Context(), request, actor, 0, err)
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body struct {
		Content     string            `json:"content"`
		Summary     string            `json:"summary"`
		ReplyTo     *int64            `json:"reply_to"`
		Recipients  []string          `json:"recipients"`
		Options     []json.RawMessage `json:"options"`
		Recommended *int              `json:"recommended"`
	}
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		h.recordWriteRefusal(request.Context(), request, actor, threadID, err)
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.createRequest(writer, request, actor, threadID, body.Content, body.Summary, body.ReplyTo, body.Recipients, body.Options, body.Recommended)
}

func (h *Handler) createRequest(writer http.ResponseWriter, request *http.Request, actor domain.Actor, threadID int64, content, summary string, replyTo *int64, recipients []string, rawOptions []json.RawMessage, recommended *int) {
	if len(recipients) == 0 {
		recErr := domain.InvalidInput(
			apiv3.CodeRecipientRequired,
			"At least one recipient is required to post a request.",
			"Specify one or more participant references in 'recipients'.",
			apiv3.FieldProblem{Name: "recipients", Problem: "must contain at least one recipient"},
		)
		h.recordWriteRefusal(request.Context(), request, actor, threadID, recErr)
		httpx.WriteError(writer, request, h.deps.Logger, recErr)
		return
	}

	var parsedOptions []string
	for _, rawOpt := range rawOptions {
		var s string
		if err := json.Unmarshal(rawOpt, &s); err == nil {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				parsedOptions = append(parsedOptions, trimmed)
			}
			continue
		}
		var obj struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(rawOpt, &obj); err == nil {
			if trimmed := strings.TrimSpace(obj.Label); trimmed != "" {
				parsedOptions = append(parsedOptions, trimmed)
			}
		}
	}

	msg, err := h.deps.Messaging.PostMessage(request.Context(), actor, messagingapp.PostMessageInput{
		ThreadID:          threadID,
		Content:           content,
		Summary:           summary,
		ReplyTo:           replyTo,
		RequestRecipients: recipients,
		Options:           parsedOptions,
		Recommended:       recommended,
	})
	if err != nil {
		h.recordWriteRefusal(request.Context(), request, actor, threadID, err)
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, createRequestPayload{
		Message:          h.singleMessageToJSONForViewer(request.Context(), msg, actor),
		RecipientsStatus: h.recipientsStatusToJSONForViewer(request.Context(), msg.RecipientsStatus, actor.UserID),
		Reminders:        conductRemindersToJSON(h.withAgentNews(request, actor, msg.Reminders)),
		UnwokenNote:      msg.UnwokenNote,
	})
}

func (h *Handler) handleListThreadRequests(w http.ResponseWriter, r *http.Request) {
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

	page, err := h.deps.Messaging.ListThreadRequests(r.Context(), actor, threadID, q.Get("state"), limit, afterID, beforeID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	agentsMap, sessMap := h.lookupMessageIdentities(r.Context(), actor.UserID, page.Items)
	teamName := h.lookupThreadTeamNames(r.Context(), []int64{threadID})[threadID]
	items := make([]httpx.MessageJSON, 0, len(page.Items))
	for _, m := range page.Items {
		items = append(items, httpx.MessageToJSONForViewer(m, actor, agentsMap, sessMap, teamName))
	}
	httpx.WriteJSON(w, http.StatusOK, threadRequestsPayload{
		Items:      items,
		Total:      page.Total,
		HasMore:    page.HasMore,
		NextCursor: httpx.NullableStrPtr(page.NextCursor),
	})
}

func (h *Handler) handleUpdateRequestStatus(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	requestID, err := httpx.ParsePositiveID(r.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body requestStatusBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.UpdateRequestStatus(r.Context(), actor, messagingapp.UpdateRequestStatusInput{
		MessageID:  requestID,
		State:      body.State,
		ETAMinutes: body.ETAMinutes,
		Result:     body.Result,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rsAgentIDs := make([]int64, 0, len(res.All)+1)
	if res.Status.AgentID > 0 {
		rsAgentIDs = append(rsAgentIDs, res.Status.AgentID)
	}
	for _, rs := range res.All {
		if rs.AgentID > 0 {
			rsAgentIDs = append(rsAgentIDs, rs.AgentID)
		}
	}
	agentsMap, _ := h.reads().LookupAgentIdentities(r.Context(), actor.UserID, rsAgentIDs, nil)
	httpx.WriteJSON(w, http.StatusOK, updateRequestStatusPayload{
		RequestID: res.RequestID,
		ThreadID:  res.ThreadID,
		Status:    httpx.RequestStatusToJSONForViewer(res.Status, actor.UserID, agentsMap),
		Request: updateRequestStatusRequestJSON{
			Statuses: httpx.RequestStatusesToJSONForViewer(res.All, actor.UserID, agentsMap),
		},
	})
}

type postMessagePayload = apiv3.PostMessageResponse

type createRequestPayload = apiv3.CreateRequestResponse

type threadRequestsPayload = apiv3.ThreadRequestsResponse

type updateRequestStatusRequestJSON = apiv3.UpdateRequestStatusInner

type updateRequestStatusPayload = apiv3.UpdateRequestStatusResponse
