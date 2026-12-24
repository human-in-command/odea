package messaging

import (
	"context"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
)

// threadListIDs are the ids a page of the thread list needs resolved.
type threadListIDs struct {
	threads, agents, sessions, teams []int64
}

// collectThreadListIDs gathers the threads, agents, sessions and teams a page
// of the thread list refers to, each id once.
func collectThreadListIDs(items []domain.ThreadDetail) threadListIDs {
	agentSet := make(map[int64]struct{})
	sessionSet := make(map[int64]struct{})
	teamSet := make(map[int64]struct{})
	ids := threadListIDs{threads: make([]int64, 0, len(items))}
	for _, th := range items {
		ids.threads = append(ids.threads, th.ID)
		if th.Scope == "team" && th.TeamID != nil && *th.TeamID > 0 {
			teamSet[*th.TeamID] = struct{}{}
		}
		if th.CreatedBy > 0 {
			agentSet[th.CreatedBy] = struct{}{}
		}
		for _, p := range th.Participants {
			if p.AgentID > 0 {
				agentSet[p.AgentID] = struct{}{}
			}
			if p.SessionID != nil && *p.SessionID > 0 {
				sessionSet[*p.SessionID] = struct{}{}
			}
		}
	}
	ids.agents = httpx.Int64Keys(agentSet)
	ids.sessions = httpx.Int64Keys(sessionSet)
	ids.teams = httpx.Int64Keys(teamSet)
	return ids
}

// threadListBuilder holds what a page of the thread list was loaded with, and
// renders one thread of the page from it.
type threadListBuilder struct {
	actor         domain.Actor
	now           time.Time
	agentsMap     map[int64]httpx.AgentIdentityRow
	sessMap       map[int64]httpx.SessionRuntimeRow
	teamsMap      map[int64]threadTeamMeta
	workingMap    map[int64]ThreadWorkingState
	humanAgentID  int64
	pins          map[int64]threadListPin
	msgCounts     map[int64]int
	partMsgCounts map[[2]int64]int
	openReqs      map[int64]int
	goalMsgsSince map[int64]int
	lastMsgInfo   map[int64]threadListLastMessage
	nextWakeups   map[int64]threadNextWakeupResponse
}

// buildThreadListItemsJSON renders a page of the thread list. `contexts` holds the threads'
// derived work/personal contexts when the caller already loaded them (context filter); nil
// loads them here. The contexts' unread parts are merged into `unread`.
func (h *Handler) buildThreadListItemsJSON(ctx context.Context, actor domain.Actor, items []domain.ThreadDetail, contexts map[int64]httpx.ThreadContext, unread *messagingapp.UnreadParts) []threadListItemResponse {
	timer := httpx.StageTimerFromContext(ctx)
	out := make([]threadListItemResponse, 0, len(items))
	if len(items) == 0 {
		return out
	}

	ids := collectThreadListIDs(items)
	b := &threadListBuilder{actor: actor, now: h.deps.Clock.Now().UTC()}
	b.agentsMap, b.sessMap = h.reads().LookupThreadListIdentities(ctx, actor.UserID, ids.agents, ids.sessions)
	b.teamsMap = h.lookupThreadTeams(ctx, ids.teams)
	timer.Mark("identities")

	b.workingMap = h.ComputeThreadsWorkingState(ctx, actor.UserID, ids.threads, false)
	timer.Mark("working_state")
	b.humanAgentID = h.loadThreadListHumanAgentID(ctx, actor.UserID)
	b.pins = h.loadThreadListPins(ctx, actor.UserID, ids.threads)
	b.msgCounts, b.partMsgCounts = h.loadThreadListMessageCounts(ctx, ids.threads)
	b.openReqs = h.loadThreadListOpenRequests(ctx, ids.threads)
	b.lastMsgInfo = h.loadThreadListLastMessages(ctx, actor.UserID, ids.threads, b.agentsMap)
	b.goalMsgsSince = h.loadThreadListGoalCounts(ctx, items)
	b.nextWakeups = h.loadThreadListNextWakeups(ctx, ids.threads)

	for _, th := range items {
		out = append(out, b.item(th))
	}
	timer.Mark("per_thread_data")
	if contexts == nil {
		contexts = h.reads().LoadThreadContexts(ctx, actor.UserID, ids.threads)
	}
	for _, th := range items {
		unread.Add(contexts[th.ID].Unread...)
	}
	timer.Mark("contexts")
	for i, th := range items {
		setThreadListItemContext(&out[i], contexts[th.ID])
	}
	return out
}

// createdBy is the identity object of the thread's creator, or a bare one
// built from its handle when the agent is unknown.
func (b *threadListBuilder) createdBy(th domain.ThreadDetail) *httpx.AgentIdentityResponse {
	if ident, ok := b.agentsMap[th.CreatedBy]; ok {
		return httpx.AgentIdentityToJSONForViewer(ident, b.actor.UserID)
	}
	if th.CreatedByHandle == "" {
		return nil
	}
	return httpx.BareIdentity(th.CreatedByHandle)
}

// participants renders the participants of a thread sorted by handle, and
// tells whether the viewer is one of them (meParticipant, with their human
// agent or session) and whether the calling session is (callerParticipant).
func (b *threadListBuilder) participants(th domain.ThreadDetail) (parts []threadListParticipantResponse, meParticipant, callerParticipant bool) {
	sortedParts := make([]domain.ThreadParticipant, len(th.Participants))
	copy(sortedParts, th.Participants)
	sort.Slice(sortedParts, func(i, j int) bool {
		hi := httpx.ParticipantHandleV3(sortedParts[i], b.agentsMap)
		hj := httpx.ParticipantHandleV3(sortedParts[j], b.agentsMap)
		if hi != hj {
			return hi < hj
		}
		return sortedParts[i].ID < sortedParts[j].ID
	})
	parts = make([]threadListParticipantResponse, 0, len(sortedParts))
	for _, p := range sortedParts {
		if b.humanAgentID > 0 && p.AgentID == b.humanAgentID {
			meParticipant = true
		}
		if b.actor.Kind == domain.ActorSession && b.actor.AgentID == p.AgentID &&
			(p.SessionID == nil || *p.SessionID == b.actor.SessionID) {
			callerParticipant = true
			meParticipant = true
		}
		ident := b.agentsMap[p.AgentID]
		handle := ident.Handle
		if handle == "" {
			handle = p.Handle()
		}
		if httpx.IsGatewayParticipant(p.AgentType, p.MachineName, handle) || httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, handle) {
			continue
		}
		var si *httpx.SessionRuntimeRow
		if p.SessionID != nil {
			if row, ok := b.sessMap[*p.SessionID]; ok {
				si = &row
			}
		}
		parts = append(parts, threadListParticipantToJSON(b.actor.UserID, p, handle, ident, si, b.partMsgCounts[[2]int64{th.ID, p.AgentID}]))
	}
	return parts, meParticipant, callerParticipant
}

// threadListEntryMode says how the viewer enters a thread.
func threadListEntryMode(th domain.ThreadDetail, callerParticipant bool) string {
	switch {
	case callerParticipant:
		return "participant"
	case th.Scope == "team":
		return "team"
	case normalizeAccessV3(th.Access) == "free":
		return "free"
	}
	return "request"
}

// item renders one thread of the page.
func (b *threadListBuilder) item(th domain.ThreadDetail) threadListItemResponse {
	parts, meParticipant, callerParticipant := b.participants(th)

	var teamVis *string
	if th.Scope == "team" && th.TeamVisibility != "" {
		teamVis = httpx.PtrOf(th.TeamVisibility)
	}

	reviewedAt := domain.GoalReviewedAt(th.Goal, th.GoalReviewedAt, th.CreatedAt)
	var goalDate *string
	goalStale := false
	goalMessagesSince := 0
	if reviewedAt != nil {
		goalDate = httpx.PtrOf(domain.GoalShortDate(reviewedAt))
		goalMessagesSince = b.goalMsgsSince[th.ID]
		goalStale = domain.GoalIsStale(th.Goal, reviewedAt, goalMessagesSince, b.now)
	}

	var markObj *threadMarkResponse
	pinned := false
	if pr, ok := b.pins[th.ID]; ok {
		markObj = threadMarkToJSON(pr.kind, pr.note, pr.pinnedAt)
		pinned = pr.kind == "pin"
	}

	lm := b.lastMsgInfo[th.ID]
	lastVisibleID := th.LastMessageID
	if lm.id > 0 {
		lastVisibleID = httpx.PtrOf(lm.id)
	}
	lastMessageSilent := th.LastMessageID != nil && *th.LastMessageID > 0 && lm.id > 0 && *th.LastMessageID > lm.id

	var nextWakeup *threadNextWakeupResponse
	if nw, ok := b.nextWakeups[th.ID]; ok {
		nextWakeup = &nw
	}

	mandateMode := th.MandateMode
	if mandateMode == "" {
		mandateMode = "floating"
	}

	working := b.workingMap[th.ID]
	return threadListItemResponse{
		Access:               domain.ThreadAccess(normalizeAccessV3(th.Access)),
		BackgroundJobAgents:  httpx.NonNilStrings(working.BackgroundJobAgents),
		CreatedAt:            th.CreatedAt.UTC().Format(time.RFC3339Nano),
		CreatedBy:            b.createdBy(th),
		Dimmed:               false,
		Entry:                domain.ThreadEntry(threadListEntryMode(th, callerParticipant)),
		Goal:                 httpx.NullableStrPtr(th.Goal),
		GoalDate:             goalDate,
		GoalMessagesSince:    goalMessagesSince,
		GoalReviewedAt:       httpx.NullableTimeStr(reviewedAt),
		GoalReviewedBy:       httpx.NullableStrPtr(b.maskText(th.GoalReviewedBy)),
		GoalStale:            goalStale,
		HasBackgroundJob:     working.HasBackgroundJob,
		HasWorkingAgent:      working.HasWorkingAgent,
		ID:                   th.ID,
		LastActivityAt:       th.LastActivityAt.UTC().Format(time.RFC3339Nano),
		LastMessageAuthor:    lm.author,
		LastMessageID:        th.LastMessageID,
		LastMessageKind:      NullableMessageKindPtr(lm.kind),
		LastMessageSilent:    lastMessageSilent,
		LastVisibleMessageID: lastVisibleID,
		Mandate:              threadMandateResponse{Mode: domain.ThreadMandateMode(mandateMode)},
		Mark:                 markObj,
		MeParticipant:        meParticipant,
		MessagesCount:        b.msgCounts[th.ID],
		NextWakeup:           nextWakeup,
		OpenRequests:         b.openReqs[th.ID],
		Participant:          callerParticipant,
		Participants:         parts,
		ParticipantsCount:    len(parts),
		Pinned:               pinned,
		RefersTo:             th.RefersTo,
		Scope:                th.Scope,
		State:                domain.ThreadState(th.State),
		Subject:              th.Subject,
		Team:                 threadTeamJSON(th.Scope, th.TeamID, b.teamsMap),
		TeamVisibility:       teamVis,
		Tier:                 domain.ThreadTier(computeThreadTier(th.LastActivityAt, b.now)),
		Type:                 domain.ThreadType(th.Type),
		WorkingAgents:        httpx.NonNilStrings(working.WorkingAgents),
		WorkingVia:           httpx.NullableStrPtr(working.Via),
	}
}

// setThreadListItemContext fills the context fields of a list item: the same
// five keys, with the same non-nil defaults, as threadContextJSON.
func setThreadListItemContext(item *threadListItemResponse, c httpx.ThreadContext) {
	item.Spaces = httpx.NonNilStrings(c.Spaces.Keys)
	item.AllSpaces = c.Spaces.AllSpaces
	item.ContextProjects = httpx.NonNilStrings(c.Projects)
	item.AwaitsMe = c.AwaitsMe
	item.MyWakeup = c.MyWakeup
}

// maskText: a handle written as text, as the viewer may read it.
func (b *threadListBuilder) maskText(handle string) string {
	return httpx.MaskFromRows(b.actor.UserID, b.agentsMap)(handle)
}
