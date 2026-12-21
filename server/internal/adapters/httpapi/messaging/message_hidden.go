package messaging

import (
	"context"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

// messageHiddenResponse is a message after a hide, unhide or delete call.
// Fields follow the sorted JSON names, the order the former map encoder used.
type messageHiddenResponse struct {
	Already    bool                         `json:"already"`
	ArchivedAt *string                      `json:"archived_at"`
	ArchivedBy *string                      `json:"archived_by"`
	Author     *httpx.AgentIdentityResponse `json:"author"`
	Content    string                       `json:"content"`
	CreatedAt  string                       `json:"created_at"`
	Deleted    bool                         `json:"deleted"`
	Hidden     bool                         `json:"hidden"`
	HiddenAt   *string                      `json:"hidden_at"`
	HiddenBy   *string                      `json:"hidden_by"`
	ID         int64                        `json:"id"`
	Kind       domain.MessageKind           `json:"kind"`
	ReplyTo    *int64                       `json:"reply_to"`
	Summary    *string                      `json:"summary"`
	ThreadID   int64                        `json:"thread_id"`
}

func (h *Handler) HandleDeleteOrHideMessage(w http.ResponseWriter, r *http.Request) {
	h.handleSetMessageHidden(w, r, true)
}

func (h *Handler) HandleHideMessage(w http.ResponseWriter, r *http.Request) {
	h.handleSetMessageHidden(w, r, true)
}

func (h *Handler) HandleUnhideMessage(w http.ResponseWriter, r *http.Request) {
	h.handleSetMessageHidden(w, r, false)
}

func (h *Handler) handleSetMessageHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !h.requireMessagingService(w, r) {
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	th, err := h.deps.LoadThreadForAction(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.SetMessageHiddenParity(r.Context(), actor, th, threadID, messageID, hide)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	target := res.Target
	var hiderRows map[int64]httpx.AgentIdentityRow
	if target.AuthorAgent != nil {
		hiderRows, _ = h.reads().LookupAgentIdentities(r.Context(), actor.UserID, []int64{*target.AuthorAgent}, nil)
	}
	hidBy := httpx.MaskedPtr(httpx.MaskFromRows(actor.UserID, hiderRows), target.ArchivedBy)
	httpx.WriteJSON(w, http.StatusOK, messageHiddenResponse{
		Already:    !res.Changed,
		ArchivedAt: httpx.OptionalTimeString(target.ArchivedAt),
		ArchivedBy: hidBy,
		Author:     h.hideTargetAuthor(r.Context(), actor, target),
		Content:    target.Content,
		CreatedAt:  target.CreatedAt.UTC().Format(time.RFC3339Nano),
		Deleted:    target.DeletedAt != nil,
		Hidden:     target.ArchivedAt != nil,
		HiddenAt:   httpx.OptionalTimeString(target.ArchivedAt),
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
func (h *Handler) hideTargetAuthor(ctx context.Context, actor domain.Actor, t messagingports.MessageHideTarget) *httpx.AgentIdentityResponse {
	if t.AuthorAgent == nil {
		return nil
	}
	var sessIDs []int64
	if t.AuthorSession != nil {
		sessIDs = []int64{*t.AuthorSession}
	}
	agentsMap, sessMap := h.reads().LookupAgentIdentities(ctx, actor.UserID, []int64{*t.AuthorAgent}, sessIDs)
	ident, ok := agentsMap[*t.AuthorAgent]
	if !ok || ident.Handle == "" {
		ident = hideFallbackIdentity(t)
	}
	if t.AuthorSession != nil {
		ident.SessionID = t.AuthorSession
		if si, ok := sessMap[*t.AuthorSession]; ok {
			if si.Code != "" {
				c := si.Code
				ident.SessionCode = &c
			}
			if si.Role != "" {
				role := si.Role
				ident.SessionRole = &role
			}
		}
	}
	return httpx.AgentIdentityToJSONForViewer(ident, actor.UserID)
}

func hideFallbackIdentity(t messagingports.MessageHideTarget) httpx.AgentIdentityRow {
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
	return httpx.AgentIdentityRow{Handle: handle, Name: name, Machine: mach, Repo: "aucun"}
}
