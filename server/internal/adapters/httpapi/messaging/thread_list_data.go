package messaging

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

// threadListPin is the pin or mark a viewer set on a thread.
type threadListPin struct {
	kind     string
	note     *string
	pinnedAt time.Time
}

// threadListLastMessage is the last visible message of a thread; author is
// already masked for a foreign agent.
type threadListLastMessage struct {
	id     int64
	kind   string
	author *string
}

// threadListRawLastMessage is a last message as read from the database, before
// the author of a foreign agent is replaced by its public name.
type threadListRawLastMessage struct {
	tid     int64
	mid     int64
	kind    string
	agentID *int64
	aType   string
	ownerID int64
	author  *string
}

// isForeignAgent tells whether the author is an agent of another owner, whose
// name the viewer must not see.
func (r threadListRawLastMessage) isForeignAgent(viewerUserID int64) bool {
	return r.agentID != nil && *r.agentID > 0 && httpx.IsForeignOwner(viewerUserID, r.ownerID) && !httpx.IsHumanAgentType(r.aType) && !domain.IsGuestAgentType(r.aType)
}

// visibleAuthor is the author as the viewer may see it: a foreign agent shows
// its public name.
func (r threadListRawLastMessage) visibleAuthor(viewerUserID int64, agentsMap map[int64]httpx.AgentIdentityRow, extraPub map[int64]domain.PublicAgentName) *string {
	if !r.isForeignAgent(viewerUserID) {
		return r.author
	}
	var pub string
	if ident, ok := agentsMap[*r.agentID]; ok {
		pub = ident.PublicNameForForeign()
	} else if pn, ok := extraPub[*r.agentID]; ok {
		pub = pn.Name
	} else {
		pub = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: r.aType}).Name
	}
	return &pub
}

// applyThreadListBundle loads viewer and per-thread metadata for a page in one
// SQL round-trip and populates b.
func (h *Handler) applyThreadListBundle(ctx context.Context, viewerUserID int64, threadIDs []int64, items []domain.ThreadDetail, b *threadListBuilder) {
	b.pins = make(map[int64]threadListPin)
	b.msgCounts = make(map[int64]int)
	b.partMsgCounts = make(map[[2]int64]int)
	b.openReqs = make(map[int64]int)
	b.lastMsgInfo = make(map[int64]threadListLastMessage)
	b.goalMsgsSince = make(map[int64]int)
	b.nextWakeups = make(map[int64]threadNextWakeupResponse)
	if h.deps.Messaging == nil || len(threadIDs) == 0 {
		return
	}

	goalThreadIDs := make([]int64, 0, len(items))
	goalReviewedAts := make([]time.Time, 0, len(items))
	for _, th := range items {
		if rev := domain.GoalReviewedAt(th.Goal, th.GoalReviewedAt, th.CreatedAt); rev != nil {
			goalThreadIDs = append(goalThreadIDs, th.ID)
			goalReviewedAts = append(goalReviewedAts, *rev)
		}
	}

	bundle, err := h.deps.Messaging.LoadThreadListBundle(ctx, messagingports.ThreadListBundleInput{
		ViewerUserID:  viewerUserID,
		ThreadIDs:     threadIDs,
		GoalThreadIDs: goalThreadIDs,
		GoalSinceAts:  goalReviewedAts,
	})
	if err != nil {
		return
	}

	b.humanAgentID = bundle.HumanAgentID
	for _, r := range bundle.Pins {
		b.pins[r.ThreadID] = threadListPin{kind: r.Kind, note: r.Note, pinnedAt: r.PinnedAt}
	}
	for _, r := range bundle.MessageCounts {
		b.msgCounts[r.ThreadID] += r.Count
		if r.AuthorAgentID > 0 {
			b.partMsgCounts[[2]int64{r.ThreadID, r.AuthorAgentID}] = r.Count
		}
	}
	for _, r := range bundle.OpenRequestCounts {
		b.openReqs[r.ThreadID] = r.Count
	}
	for _, r := range bundle.GoalMessageCounts {
		b.goalMsgsSince[r.ThreadID] = r.Count
	}
	for _, r := range bundle.NextWakeups {
		b.nextWakeups[r.ThreadID] = threadNextWakeupResponse{
			At:        r.NextFireAt.UTC().Format(time.RFC3339Nano),
			Body:      r.Body,
			Recurring: r.Recurring,
		}
	}
	h.populateLastMessages(ctx, viewerUserID, bundle.LastMessages, b.agentsMap, b.lastMsgInfo)
}

func (h *Handler) populateLastMessages(
	ctx context.Context,
	viewerUserID int64,
	rows []messagingports.ThreadLastMessageRaw,
	agentsMap map[int64]httpx.AgentIdentityRow,
	out map[int64]threadListLastMessage,
) {
	if len(rows) == 0 {
		return
	}
	rawLast := make([]threadListRawLastMessage, 0, len(rows))
	var foreignLastIDs []int64
	for _, row := range rows {
		r := threadListRawLastMessage{
			tid:     row.ThreadID,
			mid:     row.MessageID,
			kind:    row.Kind,
			agentID: row.AgentID,
			aType:   row.AgentType,
			ownerID: row.OwnerID,
			author:  row.Author,
		}
		if r.isForeignAgent(viewerUserID) {
			if _, ok := agentsMap[*r.agentID]; !ok {
				foreignLastIDs = append(foreignLastIDs, *r.agentID)
			}
		}
		rawLast = append(rawLast, r)
	}
	extraPub := h.reads().ResolvePublicAgentNames(ctx, foreignLastIDs, nil)
	for _, r := range rawLast {
		out[r.tid] = threadListLastMessage{id: r.mid, kind: r.kind, author: r.visibleAuthor(viewerUserID, agentsMap, extraPub)}
	}
}
