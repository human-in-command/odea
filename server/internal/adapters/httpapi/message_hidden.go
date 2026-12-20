package httpapi

import (
	"context"
	"net/http"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// messageHiddenResponse is a message after a hide, unhide or delete call.
// Fields follow the sorted JSON names, the order the former map encoder used.
type messageHiddenResponse struct {
	Already    bool                   `json:"already"`
	ArchivedAt *string                `json:"archived_at"`
	ArchivedBy *string                `json:"archived_by"`
	Author     *agentIdentityResponse `json:"author"`
	Content    string                 `json:"content"`
	CreatedAt  string                 `json:"created_at"`
	Deleted    bool                   `json:"deleted"`
	Hidden     bool                   `json:"hidden"`
	HiddenAt   *string                `json:"hidden_at"`
	HiddenBy   *string                `json:"hidden_by"`
	ID         int64                  `json:"id"`
	Kind       domain.MessageKind     `json:"kind"`
	ReplyTo    *int64                 `json:"reply_to"`
	Summary    *string                `json:"summary"`
	ThreadID   int64                  `json:"thread_id"`
}

func (rt *Router) handleDeleteOrHideMessage(w http.ResponseWriter, r *http.Request) {
	rt.handleSetMessageHidden(w, r, true)
}

func (rt *Router) handleHideMessage(w http.ResponseWriter, r *http.Request) {
	rt.handleSetMessageHidden(w, r, true)
}

func (rt *Router) handleUnhideMessage(w http.ResponseWriter, r *http.Request) {
	rt.handleSetMessageHidden(w, r, false)
}

func (rt *Router) handleSetMessageHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	actor, _ := ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !rt.requireMessagingService(w, r) {
		return
	}
	threadID, err := parsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	messageID, err := parsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	th, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, false)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.Messaging.SetMessageHiddenParity(r.Context(), actor, th, threadID, messageID, hide)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	target := res.Target
	var hiderRows map[int64]agentIdentityRow
	if target.AuthorAgent != nil {
		hiderRows, _ = rt.lookupAgentIdentities(r.Context(), actor.UserID, []int64{*target.AuthorAgent}, nil)
	}
	hidBy := maskedPtr(maskFromRows(actor.UserID, hiderRows), target.ArchivedBy)
	WriteJSON(w, http.StatusOK, messageHiddenResponse{
		Already:    !res.Changed,
		ArchivedAt: optionalTimeString(target.ArchivedAt),
		ArchivedBy: hidBy,
		Author:     rt.hideTargetAuthor(r.Context(), actor, target),
		Content:    target.Content,
		CreatedAt:  target.CreatedAt.UTC().Format(time.RFC3339Nano),
		Deleted:    target.DeletedAt != nil,
		Hidden:     target.ArchivedAt != nil,
		HiddenAt:   optionalTimeString(target.ArchivedAt),
		HiddenBy:   hidBy,
		ID:         messageID,
		Kind:       domain.MessageKind(target.Kind),
		ReplyTo:    target.ReplyTo,
		Summary:    target.Summary,
		ThreadID:   threadID,
	})
}

// hideTargetAuthor builds the author identity in the same shape as
// GET /messages so in-place message updates never overwrite the author with a
// bare handle string.
func (rt *Router) hideTargetAuthor(ctx context.Context, actor domain.Actor, t ports.MessageHideTarget) *agentIdentityResponse {
	if t.AuthorAgent == nil {
		return nil
	}
	var sessIDs []int64
	if t.AuthorSession != nil {
		sessIDs = []int64{*t.AuthorSession}
	}
	agentsMap, sessMap := rt.lookupAgentIdentities(ctx, actor.UserID, []int64{*t.AuthorAgent}, sessIDs)
	ident, ok := agentsMap[*t.AuthorAgent]
	if !ok || ident.Handle == "" {
		ident = hideFallbackIdentity(t)
	}
	if t.AuthorSession != nil {
		ident.SessionID = t.AuthorSession
		if si, ok := sessMap[*t.AuthorSession]; ok {
			if si.code != "" {
				c := si.code
				ident.SessionCode = &c
			}
			if si.role != "" {
				role := si.role
				ident.SessionRole = &role
			}
		}
	}
	return ident.toJSONForViewer(actor.UserID)
}

func hideFallbackIdentity(t ports.MessageHideTarget) agentIdentityRow {
	var name, mach string
	if t.AuthorName != nil {
		name = *t.AuthorName
	}
	if t.AuthorMach != nil {
		mach = *t.AuthorMach
	}
	handle := ""
	if name != "" && mach != "" {
		handle = name + "@" + mach
	}
	return agentIdentityRow{Handle: handle, Name: name, Machine: mach, Repo: "aucun"}
}
