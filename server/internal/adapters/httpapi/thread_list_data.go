package httpapi

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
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

// loadThreadListHumanAgentID resolves the operator's human agent, the one
// behind me_participant.
func (rt *Router) loadThreadListHumanAgentID(ctx context.Context, userID int64) int64 {
	if rt.deps.Messaging == nil || userID <= 0 {
		return 0
	}
	humanAgentID, _ := rt.deps.Messaging.GetHumanAgentIDForUser(ctx, userID)
	return humanAgentID
}

// loadThreadListPins loads the pins and marks of a user on the listed threads.
func (rt *Router) loadThreadListPins(ctx context.Context, userID int64, threadIDs []int64) map[int64]threadListPin {
	pins := make(map[int64]threadListPin)
	if rt.deps.Messaging == nil || userID <= 0 {
		return pins
	}
	if rows, err := rt.deps.Messaging.ListThreadPinsForUser(ctx, userID, threadIDs); err == nil {
		for _, r := range rows {
			pins[r.ThreadID] = threadListPin{kind: r.Kind, note: r.Note, pinnedAt: r.PinnedAt}
		}
	}
	return pins
}

// loadThreadListMessageCounts loads the total and per-participant message
// counts in a single pass.
func (rt *Router) loadThreadListMessageCounts(ctx context.Context, threadIDs []int64) (map[int64]int, map[[2]int64]int) {
	msgCounts := make(map[int64]int)
	partMsgCounts := make(map[[2]int64]int)
	if rt.deps.Messaging == nil {
		return msgCounts, partMsgCounts
	}
	if rows, err := rt.deps.Messaging.ListThreadMessageCounts(ctx, threadIDs); err == nil {
		for _, r := range rows {
			msgCounts[r.ThreadID] += r.Count
			if r.AuthorAgentID > 0 {
				partMsgCounts[[2]int64{r.ThreadID, r.AuthorAgentID}] = r.Count
			}
		}
	}
	return msgCounts, partMsgCounts
}

// loadThreadListOpenRequests loads the open request count per thread.
func (rt *Router) loadThreadListOpenRequests(ctx context.Context, threadIDs []int64) map[int64]int {
	openReqs := make(map[int64]int)
	if rt.deps.Messaging == nil {
		return openReqs
	}
	if rows, err := rt.deps.Messaging.ListThreadOpenRequestCounts(ctx, threadIDs); err == nil {
		for _, r := range rows {
			openReqs[r.ThreadID] = r.Count
		}
	}
	return openReqs
}

// loadThreadListLastMessages loads the last visible message per thread with a
// backward index scan per thread.
func (rt *Router) loadThreadListLastMessages(ctx context.Context, viewerUserID int64, threadIDs []int64, agentsMap map[int64]httpx.AgentIdentityRow) map[int64]threadListLastMessage {
	lastMsgInfo := make(map[int64]threadListLastMessage)
	if rt.deps.Messaging == nil {
		return lastMsgInfo
	}
	if rows, err := rt.deps.Messaging.ListThreadLastMessagesRaw(ctx, threadIDs, viewerUserID); err == nil {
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
		extraPub := rt.reads().ResolvePublicAgentNames(ctx, foreignLastIDs, nil)
		for _, r := range rawLast {
			lastMsgInfo[r.tid] = threadListLastMessage{id: r.mid, kind: r.kind, author: r.visibleAuthor(viewerUserID, agentsMap, extraPub)}
		}
	}
	return lastMsgInfo
}

// loadThreadListGoalCounts loads the non-system message counts since each
// thread's goal review timestamp in one bulk pass.
func (rt *Router) loadThreadListGoalCounts(ctx context.Context, items []domain.ThreadDetail) map[int64]int {
	goalMsgsSince := make(map[int64]int)
	if rt.deps.Messaging == nil {
		return goalMsgsSince
	}
	goalThreadIDs := make([]int64, 0, len(items))
	goalReviewedAts := make([]time.Time, 0, len(items))
	for _, th := range items {
		if rev := domain.GoalReviewedAt(th.Goal, th.GoalReviewedAt, th.CreatedAt); rev != nil {
			goalThreadIDs = append(goalThreadIDs, th.ID)
			goalReviewedAts = append(goalReviewedAts, *rev)
		}
	}
	if len(goalThreadIDs) > 0 {
		if rows, err := rt.deps.Messaging.ListThreadGoalMessageCounts(ctx, goalThreadIDs, goalReviewedAts); err == nil {
			for _, r := range rows {
				goalMsgsSince[r.ThreadID] = r.Count
			}
		}
	}
	return goalMsgsSince
}

// loadThreadListNextWakeups loads the next active wakeup per thread.
func (rt *Router) loadThreadListNextWakeups(ctx context.Context, threadIDs []int64) map[int64]threadNextWakeupResponse {
	nextWakeups := make(map[int64]threadNextWakeupResponse)
	if rt.deps.Messaging == nil {
		return nextWakeups
	}
	if rows, err := rt.deps.Messaging.ListThreadNextWakeupsRaw(ctx, threadIDs); err == nil {
		for _, r := range rows {
			nextWakeups[r.ThreadID] = threadNextWakeupResponse{
				At:        r.NextFireAt.UTC().Format(time.RFC3339Nano),
				Body:      r.Body,
				Recurring: r.Recurring,
			}
		}
	}
	return nextWakeups
}
