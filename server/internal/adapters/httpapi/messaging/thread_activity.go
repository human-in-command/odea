package messaging

import (
	"context"
	"fmt"
	"strconv"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

// ThreadWorkingState summarizes whether an open thread currently has at least
// one directly or transitively active LLM working session and/or background job
// session (including spawned child/grandchild sessions and agent-only
// delegation chains).
type ThreadWorkingState = httpx.ThreadWorkingState

type openActivitySession struct {
	id         int64
	agentID    int64
	name       string
	relaunchOf *int64
}

type threadActivityNode struct {
	id       int64
	refersTo *int64
}

func openActivitySessions(rows []messagingports.OpenActivitySessionRow) (map[int64]openActivitySession, []int64) {
	openSessions := make(map[int64]openActivitySession, len(rows))
	openSessionIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		openSessions[r.ID] = openActivitySession{
			id:         r.ID,
			agentID:    r.AgentID,
			name:       sessionActivityDisplayName(r.Role, r.Repo, r.Code, r.AgentName),
			relaunchOf: r.RelaunchOf,
		}
		openSessionIDs = append(openSessionIDs, r.ID)
	}
	return openSessions, openSessionIDs
}

func relevantThreadNodes(rows []messagingports.RelevantThreadNodeRow) (map[int64]*threadActivityNode, map[string][]int64) {
	threadsByID := make(map[int64]*threadActivityNode)
	threadsByKey := make(map[string][]int64)
	for _, r := range rows {
		if _, ok := threadsByID[r.ThreadID]; !ok {
			threadsByID[r.ThreadID] = &threadActivityNode{id: r.ThreadID, refersTo: r.RefersTo}
		}
		if r.AgentID == nil || r.AgentType == nil {
			// An ancestor thread pulled in by the recursive arm may have no participant row.
			continue
		}
		if domain.IsHumanAgentType(*r.AgentType) {
			// Humans never carry the working state: only agent participants get a key.
			continue
		}
		var key string
		if r.SessionID != nil && *r.SessionID > 0 {
			// Session-scoped participant (#<code>): isolate strictly to this session.
			key = fmt.Sprintf("s:%d", *r.SessionID)
		} else {
			// Agent-scoped participant (no #<code>): matches any open session of this agent.
			key = fmt.Sprintf("a:%d", *r.AgentID)
		}
		threadsByKey[key] = append(threadsByKey[key], r.ThreadID)
	}
	return threadsByID, threadsByKey
}

// ComputeThreadsWorkingState computes direct and transitive working-agent state
// for the requested thread IDs in a bounded number of batched queries (no N+1).
// If threadIDs is empty and includeAllOpen is false, it returns an empty map.
// When includeAllOpen is true, it returns the working state for all open threads
// reached by any currently busy session.
func (h *Handler) ComputeThreadsWorkingState(ctx context.Context, viewerUserID int64, threadIDs []int64, includeAllOpen bool) map[int64]ThreadWorkingState {
	out := make(map[int64]ThreadWorkingState)
	if h.deps.Messaging == nil || h.deps.Ephemeral == nil {
		return out
	}
	if !includeAllOpen && len(threadIDs) == 0 {
		return out
	}

	now := h.deps.Clock.Now().UTC()

	activity, err := h.deps.Messaging.LoadThreadActivity(ctx, viewerUserID, threadIDs)
	if err != nil {
		return out
	}
	openSessions, openSessionIDs := openActivitySessions(activity.Sessions)
	if len(openSessionIDs) == 0 {
		return out
	}

	presMap, err := h.deps.Ephemeral.GetPresences(ctx, openSessionIDs)
	if err != nil || len(presMap) == 0 {
		return out
	}

	workingSessionIDs, bgJobSessionIDs := classifyActivitySessions(now, openSessionIDs, presMap)
	if len(workingSessionIDs) == 0 && len(bgJobSessionIDs) == 0 {
		return out
	}

	// Build bottom-up spawn/relaunch parent edges: childSessionID -> parentSessionIDs
	// and childSessionID -> originThreadIDs.
	spawnParents := make(map[int64][]int64)
	spawnOriginThreads := make(map[int64][]int64)
	for _, os := range openSessions {
		if os.relaunchOf != nil && *os.relaunchOf > 0 {
			addSpawnParentEdge(spawnParents, os.id, *os.relaunchOf)
		}
	}
	for _, e := range activity.Edges {
		applySpawnActionRow(e.RequesterSessionID, e.TargetSessionID, e.ResultSessionID, e.OriginThreadID, spawnParents, spawnOriginThreads)
	}

	threadsByID, threadsByKey := relevantThreadNodes(activity.Nodes)

	// Cycle-safe BFS from active sessions across:
	// 1. Direct thread participation (s:<sid> and agent-level a:<agent_id> without bleeding to other s:<sid2>).
	// 2. Bottom-up spawn / relaunch parent chains (child -> parent session, child -> origin_thread_id)
	//    and upward refers_to chains (a sub-thread referring to a parent lights the parent).
	// The working state never spreads sideways: agents sharing an open thread without a
	// human light each other only through an explicit parent link.
	prop := &workingStatePropagator{
		openSessions:       openSessions,
		spawnParents:       spawnParents,
		spawnOriginThreads: spawnOriginThreads,
		threadsByID:        threadsByID,
		threadsByKey:       threadsByKey,
		states:             make(map[int64]*ThreadWorkingState),
	}
	prop.propagate(workingSessionIDs, prop.markWorking)
	prop.propagate(bgJobSessionIDs, prop.markBackgroundJob)

	if includeAllOpen {
		for tid, st := range prop.states {
			out[tid] = *st
		}
		return out
	}

	for _, tid := range threadIDs {
		if st, ok := prop.states[tid]; ok {
			out[tid] = *st
		}
	}
	return out
}

// VisibleWorkingThreadsJSON returns a JSON-ready map of thread_id -> working state
// restricted to open threads visible to actor, used by GET /api/v3/activity so live
// polling and SSE refreshes keep transitive working indicators accurate without
// leaking private threads across users.
func (h *Handler) VisibleWorkingThreadsJSON(ctx context.Context, actor domain.Actor) map[string]httpx.WorkingThreadStateJSON {
	out := make(map[string]httpx.WorkingThreadStateJSON)
	if h.deps.Messaging == nil {
		return out
	}
	workingMap := h.ComputeThreadsWorkingState(ctx, actor.UserID, nil, true)
	if len(workingMap) == 0 {
		return out
	}
	tids := make([]int64, 0, len(workingMap))
	for tid := range workingMap {
		tids = append(tids, tid)
	}
	visibleIDs, err := h.deps.Messaging.FilterVisibleOpenThreads(ctx, tids, actor.UserID)
	if err != nil {
		return out
	}
	for _, tid := range visibleIDs {
		if st, ok := workingMap[tid]; ok && (st.HasWorkingAgent || st.HasBackgroundJob) {
			out[strconv.FormatInt(tid, 10)] = httpx.WorkingThreadStateJSON{
				HasWorkingAgent:     st.HasWorkingAgent,
				Direct:              st.Direct,
				Via:                 httpx.NullableStrPtr(st.Via),
				WorkingAgents:       httpx.NonNilStrings(st.WorkingAgents),
				HasBackgroundJob:    st.HasBackgroundJob,
				BackgroundJobAgents: httpx.NonNilStrings(st.BackgroundJobAgents),
			}
		}
	}
	return out
}
