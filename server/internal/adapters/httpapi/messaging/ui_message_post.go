package messaging

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// uiPostMessageRequest is the body of a message posted from the interface.
type uiPostMessageRequest struct {
	_           struct{} `api:"name=UiMessageBody"`
	ThreadID    int64    `json:"thread_id" api:"required"`
	Content     string   `json:"content" api:"required,min=1"`
	ViewingDoc  *int64   `json:"viewing_doc"`
	For         *string  `json:"for" api:"max=200,min=1"`
	ReplyTo     *int64   `json:"reply_to" api:"min=1.0"`
	ReplyToFile *int64   `json:"reply_to_file" api:"min=1.0"`
}

// uiPostedMessageAuthor is the author object of a message posted from the UI.
type uiPostedMessageAuthor struct {
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Machine     string  `json:"machine"`
	AgentType   string  `json:"agent_type"`
	Repo        string  `json:"repo"`
	SessionID   *int64  `json:"session_id"`
	SessionCode *string `json:"session_code"`
	SessionRole *string `json:"session_role"`
}

// uiPostedMessage is the message object of the POST /api/v3/ui/message response.
type uiPostedMessage struct {
	ID          int64                 `json:"id"`
	ThreadID    int64                 `json:"thread_id"`
	Kind        domain.MessageKind    `json:"kind"`
	Author      uiPostedMessageAuthor `json:"author"`
	Content     string                `json:"content"`
	ReplyTo     *int64                `json:"reply_to"`
	ViewingDoc  *int64                `json:"viewing_doc"`
	CreatedAt   string                `json:"created_at"`
	ReplyToFile *apiv3.ReplyFile      `json:"reply_to_file,omitempty"`
}

// uiPostMessageResponse is the top-level POST /api/v3/ui/message response;
// refs is only present when the text carries resolvable references.
type uiPostMessageResponse struct {
	Message uiPostedMessage         `json:"message"`
	Refs    *httpx.TextRefsResponse `json:"refs,omitempty"`
}

// postRecipient is the agent, and possibly the session, a message is for.
type postRecipient struct {
	agent   *int64
	session *int64
}

func (h *Handler) HandleUIPostMessage(w http.ResponseWriter, r *http.Request) {
	actor, err := h.deps.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Messaging == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	var body uiPostMessageRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if body.ThreadID <= 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "thread_id must be a positive integer.", "Provide a valid thread_id."))
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Message content cannot be empty.", "Provide non-empty content."))
		return
	}
	// The interface visibility rule stays the gate before the service call: a
	// platform admin sees more threads through operatorSeesThread than the
	// interface may show.
	t, err := h.deps.LoadVisibleThread(r.Context(), actor.UserID, body.ThreadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if t.State != "open" {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict(apiv3.CodeThreadClosed, "Cannot post to a closed or archived thread.", "Reopen the thread first."))
		return
	}
	_, humanHandle, err := h.deps.EnsureHumanAgent(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.checkPostReferences(r.Context(), t.ID, body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var recipient postRecipient
	if body.For != nil && strings.TrimSpace(*body.For) != "" {
		recipient, err = h.resolvePostRecipient(r.Context(), actor, t, *body.For)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	msg, err := h.deps.Messaging.PostMessage(r.Context(), actor, messagingapp.PostMessageInput{
		ThreadID:          t.ID,
		Content:           content,
		ReplyTo:           body.ReplyTo,
		ReplyToSet:        true,
		ReplyToFile:       body.ReplyToFile,
		ForAgent:          recipient.agent,
		ForSession:        recipient.session,
		ViewingDoc:        body.ViewingDoc,
		AuthorParticipant: true,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resp := uiPostMessageResponse{Message: h.postedMessage(r.Context(), actor, humanHandle, msg.ID, t.ID, msg.Content, body, msg.CreatedAt.UTC())}
	resp.Message.ReplyToFile = h.postedReplyFile(r.Context(), actor, msg.ID)
	if refs := h.reads().ResolveTextRefs(r.Context(), actor, msg.Content); refs != nil {
		resp.Refs = refs
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

// checkPostReferences requires the viewed document and the replied message to
// belong to the thread.
func (h *Handler) checkPostReferences(ctx context.Context, threadID int64, body uiPostMessageRequest) error {
	return h.deps.Messaging.CheckUIPostReferences(ctx, threadID, body.ViewingDoc, body.ReplyTo)
}

// resolvePostRecipient reads the 'for' address: a public agent reference, a
// team availability ("dispo:<id>") or an agent or session address.
func (h *Handler) resolvePostRecipient(ctx context.Context, actor domain.Actor, t domain.ThreadSummary, forRef string) (postRecipient, error) {
	ag, sess, err := h.deps.Messaging.ResolveUIPostRecipient(ctx, actor, t.ID, t.TeamID, forRef)
	if err != nil {
		return postRecipient{}, err
	}
	return postRecipient{agent: ag, session: sess}, nil
}

// postedMessage is the message as the interface shows its own post.
func (h *Handler) postedMessage(ctx context.Context, actor domain.Actor, humanHandle string, msgID, threadID int64, content string, body uiPostMessageRequest, now time.Time) uiPostedMessage {
	authorLogin := strings.Split(humanHandle, "@")[0]
	authorDisplay := authorLogin
	if dn := h.deps.Messaging.LookupUserDisplayName(ctx, actor.UserID); dn != "" {
		authorDisplay = dn
	}
	return uiPostedMessage{
		ID:       msgID,
		ThreadID: threadID,
		Kind:     domain.MessageKindMessage,
		Author: uiPostedMessageAuthor{
			Handle:      domain.FormatHumanHandle(authorLogin),
			Name:        authorDisplay,
			DisplayName: authorDisplay,
			Machine:     "interface-" + authorLogin,
			AgentType:   "human",
			Repo:        "aucun",
		},
		Content:    content,
		ReplyTo:    body.ReplyTo,
		ViewingDoc: body.ViewingDoc,
		CreatedAt:  now.Format(time.RFC3339Nano),
	}
}

// postedReplyFile is the answered file of a message just posted, nil for none.
func (h *Handler) postedReplyFile(ctx context.Context, actor domain.Actor, msgID int64) *apiv3.ReplyFile {
	files, err := h.deps.Messaging.ListSeenReplyFiles(ctx, actor, []int64{msgID})
	if err != nil {
		h.deps.Logger.Warn("load reply file", "error", err)
		return nil
	}
	f, ok := files[msgID]
	if !ok {
		return nil
	}
	return httpx.ReplyFileToJSON(&f)
}
