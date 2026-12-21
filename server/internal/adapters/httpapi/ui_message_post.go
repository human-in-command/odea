package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// uiPostMessageRequest is the body of a message posted from the interface.
type uiPostMessageRequest struct {
	ThreadID   int64   `json:"thread_id"`
	Content    string  `json:"content"`
	ViewingDoc *int64  `json:"viewing_doc"`
	For        *string `json:"for"`
	ReplyTo    *int64  `json:"reply_to"`
}

// postRecipient is the agent, and possibly the session, a message is for.
type postRecipient struct {
	agent   *int64
	session *int64
}

func (rt *Router) handleUIPostMessage(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.Messaging == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("messaging service not configured"))
		return
	}
	var body uiPostMessageRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if body.ThreadID <= 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "thread_id must be a positive integer.", "Provide a valid thread_id."))
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Message content cannot be empty.", "Provide non-empty content."))
		return
	}
	// The interface visibility rule stays the gate before the service call: a
	// platform admin sees more threads through operatorSeesThread than the
	// interface may show.
	t, err := rt.loadVisibleThread(r.Context(), actor.UserID, body.ThreadID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if t.State != "open" {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Conflict(apiv3.CodeThreadClosed, "Cannot post to a closed or archived thread.", "Reopen the thread first."))
		return
	}
	_, humanHandle, err := rt.ensureHumanAgent(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.checkPostReferences(r.Context(), t.ID, body); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var recipient postRecipient
	if body.For != nil && strings.TrimSpace(*body.For) != "" {
		recipient, err = rt.resolvePostRecipient(r.Context(), actor, t, *body.For)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	}
	msg, err := rt.deps.Messaging.PostMessage(r.Context(), actor, app.PostMessageInput{
		ThreadID:          t.ID,
		Content:           content,
		ReplyTo:           body.ReplyTo,
		ReplyToSet:        true,
		ForAgent:          recipient.agent,
		ForSession:        recipient.session,
		ViewingDoc:        body.ViewingDoc,
		AuthorParticipant: true,
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	resp := uiPostMessageResponse{Message: rt.postedMessage(r.Context(), actor, humanHandle, msg.ID, t.ID, msg.Content, body, msg.CreatedAt.UTC())}
	if refs := rt.reads().ResolveTextRefs(r.Context(), actor, msg.Content); refs != nil {
		resp.Refs = refs
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

// checkPostReferences requires the viewed document and the replied message to
// belong to the thread.
func (rt *Router) checkPostReferences(ctx context.Context, threadID int64, body uiPostMessageRequest) error {
	return rt.deps.Messaging.CheckUIPostReferences(ctx, threadID, body.ViewingDoc, body.ReplyTo)
}

// resolvePostRecipient reads the 'for' address: a public agent reference, a
// team availability ("dispo:<id>") or an agent or session address.
func (rt *Router) resolvePostRecipient(ctx context.Context, actor domain.Actor, t uiThreadMeta, forRef string) (postRecipient, error) {
	ag, sess, err := rt.deps.Messaging.ResolveUIPostRecipient(ctx, actor, t.ID, t.TeamID, forRef)
	if err != nil {
		return postRecipient{}, err
	}
	return postRecipient{agent: ag, session: sess}, nil
}

// postedMessage is the message as the interface shows its own post.
func (rt *Router) postedMessage(ctx context.Context, actor domain.Actor, humanHandle string, msgID, threadID int64, content string, body uiPostMessageRequest, now time.Time) uiPostedMessage {
	authorLogin := strings.Split(humanHandle, "@")[0]
	authorDisplay := authorLogin
	if dn := rt.deps.Messaging.LookupUserDisplayName(ctx, actor.UserID); dn != "" {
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
