package ui

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// lastVisibleMessage is the latest message of a thread a reader would see.
type lastVisibleMessage struct {
	id     int64
	kind   domain.MessageKind
	author *string
}

// loadNextWakeups reads the next active wakeup of each thread.
func (h *Handler) loadNextWakeups(ctx context.Context, ids []int64, into map[int64]forYouNextWakeup) {
	if h.deps.UI == nil {
		return
	}
	loaded, err := h.deps.UI.ListForYouNextWakeups(ctx, ids)
	if err != nil {
		return
	}
	for tid, row := range loaded {
		into[tid] = forYouNextWakeup{
			At:        row.At.UTC().Format(time.RFC3339Nano),
			Body:      row.Body,
			Recurring: row.Recurring,
		}
	}
}

// isForeignNamed tells that the author is a non-human, non-guest agent of
// another owner: the viewer sees a public name instead.
func isForeignNamedLastVisible(r uiports.UIForYouLastVisibleRow, viewerID int64) bool {
	return r.Author != nil && r.AgentID > 0 && httpx.IsForeignOwner(viewerID, r.OwnerUserID) &&
		!httpx.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType)
}

// loadLastVisibleMessages reads the latest visible message of each thread; the
// author of a foreign agent shows under its public name.
func (h *Handler) loadLastVisibleMessages(ctx context.Context, actor domain.Actor, ids []int64, into map[int64]lastVisibleMessage) {
	if h.deps.UI == nil {
		return
	}
	list, err := h.deps.UI.ListForYouLastVisibleMessages(ctx, ids)
	if err != nil {
		return
	}
	var foreignIDs []int64
	for _, r := range list {
		if isForeignNamedLastVisible(r, actor.UserID) {
			foreignIDs = append(foreignIDs, r.AgentID)
		}
	}
	pub := h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
	for _, r := range list {
		author := r.Author
		if isForeignNamedLastVisible(r, actor.UserID) {
			pn, ok := pub[r.AgentID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: r.AgentType})
			}
			masked := pn.Name
			author = &masked
		}
		into[r.ThreadID] = lastVisibleMessage{id: r.MessageID, kind: r.Kind, author: author}
	}
}

// loadThreadExcerpts reads the three latest non-system messages of each thread.
func (h *Handler) loadThreadExcerpts(ctx context.Context, actor domain.Actor, ids []int64, into map[int64][]forYouExcerpt) {
	if h.deps.UI == nil {
		return
	}
	list, err := h.deps.UI.ListForYouThreadExcerpts(ctx, ids)
	if err != nil {
		return
	}
	var foreignIDs []int64
	for _, r := range list {
		if httpx.IsForeignOwner(actor.UserID, r.OwnerUserID) && !httpx.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType) {
			foreignIDs = append(foreignIDs, r.AgentID)
		}
	}
	pub := h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
	for _, r := range list {
		out := excerptOf(r, actor, pub)
		if r.ReplyFile != nil {
			parent := r.ReplyTo
			out.ReplyTo, out.ReplyToFile = &parent, httpx.ReplyFileToJSON(r.ReplyFile)
		}
		into[r.ThreadID] = append(into[r.ThreadID], out)
	}
}

// excerptOf shows a message excerpt; a foreign agent keeps only a public name.
func excerptOf(r uiports.UIForYouExcerptRow, actor domain.Actor, pub map[int64]domain.PublicAgentName) forYouExcerpt {
	isForeign := httpx.IsForeignOwner(actor.UserID, r.OwnerUserID)
	isGuest := httpx.IsGatewayParticipant(r.AgentType, "", r.Author)
	out := forYouExcerpt{
		Author:            r.Author,
		AuthorRepo:        r.Repo,
		AuthorType:        r.AgentType,
		AuthorSessionCode: r.SessionCode,
		AuthorSessionRole: r.SessionRole,
		CreatedAt:         r.CreatedAt.UTC().Format(time.RFC3339Nano),
		Excerpt:           r.Excerpt,
		External:          isForeign || isGuest,
	}
	if isForeign {
		if !httpx.IsHumanAgentType(r.AgentType) && !isGuest {
			pn, ok := pub[r.AgentID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: r.AgentType})
			}
			out.Author = pn.Name
			src := pn.Source
			out.PublicNameSource = &src
			out.AuthorSessionCode = nil
		}
		out.AuthorRepo = ""
	}
	if r.AutoRequestID > 0 {
		// AutomaticField admits the signed-in person only: an agent or a guest sees neither field.
		out.Automatic = domain.AutomaticField(actor, true)
		if out.Automatic != nil {
			id := r.AutoRequestID
			out.RequestID = &id
		}
	}
	return out
}
