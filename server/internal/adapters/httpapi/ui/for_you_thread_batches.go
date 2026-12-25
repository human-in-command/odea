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

// isForeignNamedLastVisible tells that the author is a non-human, non-guest agent of
// another owner: the viewer sees a public name instead.
func isForeignNamedLastVisible(r uiports.UIForYouLastVisibleRow, viewerID int64) bool {
	return r.Author != nil && r.AgentID > 0 && httpx.IsForeignOwner(viewerID, r.OwnerUserID) &&
		!httpx.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType)
}

func isForeignNamedExcerpt(r uiports.UIForYouExcerptRow, viewerID int64) bool {
	return r.AgentID > 0 && httpx.IsForeignOwner(viewerID, r.OwnerUserID) &&
		!httpx.IsHumanAgentType(r.AgentType) && !httpx.IsGatewayParticipant(r.AgentType, "", r.Author)
}

func (h *Handler) listForYouLastVisibleRows(ctx context.Context, ids []int64) []uiports.UIForYouLastVisibleRow {
	if h.deps.UI == nil {
		return nil
	}
	list, err := h.deps.UI.ListForYouLastVisibleMessages(ctx, ids)
	if err != nil {
		return nil
	}
	return list
}

func (h *Handler) listForYouThreadExcerptRows(ctx context.Context, ids []int64) []uiports.UIForYouExcerptRow {
	if h.deps.UI == nil {
		return nil
	}
	list, err := h.deps.UI.ListForYouThreadExcerpts(ctx, ids)
	if err != nil {
		return nil
	}
	return list
}

// resolveThreadCardPublicNames batches public-name resolution across last-visible and excerpts.
func (h *Handler) resolveThreadCardPublicNames(
	ctx context.Context,
	viewerID int64,
	lastVis []uiports.UIForYouLastVisibleRow,
	excerpts []uiports.UIForYouExcerptRow,
) map[int64]domain.PublicAgentName {
	var foreignIDs []int64
	for _, r := range lastVis {
		if isForeignNamedLastVisible(r, viewerID) {
			foreignIDs = append(foreignIDs, r.AgentID)
		}
	}
	for _, r := range excerpts {
		if isForeignNamedExcerpt(r, viewerID) {
			foreignIDs = append(foreignIDs, r.AgentID)
		}
	}
	if len(foreignIDs) == 0 {
		return nil
	}
	return h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
}

// applyLastVisibleMessages maps each thread's latest visible message with public names.
func applyLastVisibleMessages(
	viewerID int64,
	list []uiports.UIForYouLastVisibleRow,
	pub map[int64]domain.PublicAgentName,
	into map[int64]lastVisibleMessage,
) {
	for _, r := range list {
		author := r.Author
		if isForeignNamedLastVisible(r, viewerID) {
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

// applyThreadExcerpts maps up to three latest non-system messages per thread.
func applyThreadExcerpts(
	actor domain.Actor,
	list []uiports.UIForYouExcerptRow,
	pub map[int64]domain.PublicAgentName,
	into map[int64][]forYouExcerpt,
) {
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
