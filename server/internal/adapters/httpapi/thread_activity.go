package httpapi

import (
	"context"
	"fmt"
	"strconv"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

const (
	backgroundJobDetailFR = "job de fond"
	backgroundJobDetailEN = "background job"
)

// threadWorkingState summarizes whether an open thread currently has at least
// one directly or transitively active LLM working session and/or background job
// session (including spawned child/grandchild sessions and agent-only
// delegation chains).
type threadWorkingState struct {
	HasWorkingAgent     bool
	Direct              bool
	Via                 string
	WorkingAgents       []string
	HasBackgroundJob    bool
	BackgroundJobAgents []string
}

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

func (rt *Router) loadOpenActivitySessions(ctx context.Context, viewerUserID int64) (map[int64]openActivitySession, []int64, map[int64]struct{}) {
	openSessions := make(map[int64]openActivitySession)
	openSessionIDs := make([]int64, 0)
	openAgentIDSet := make(map[int64]struct{})

	rows, err := rt.deps.Messaging.ListOpenActivitySessions(ctx, viewerUserID)
	if err != nil {
		return openSessions, openSessionIDs, openAgentIDSet
	}
	for _, r := range rows {
		openSessions[r.ID] = openActivitySession{
			id:         r.ID,
			agentID:    r.AgentID,
			name:       sessionActivityDisplayName(r.Role, r.Repo, r.Code, r.AgentName),
			relaunchOf: r.RelaunchOf,
		}
		openSessionIDs = append(openSessionIDs, r.ID)
		openAgentIDSet[r.AgentID] = struct{}{}
	}
	return openSessions, openSessionIDs, openAgentIDSet
}

func (rt *Router) loadSpawnActionEdges(ctx context.Context, openSessionIDs []int64, spawnParents, spawnOriginThreads map[int64][]int64) {
	if edges, err := rt.deps.Messaging.ListSpawnActionEdges(ctx, openSessionIDs); err == nil {
		for _, e := range edges {
			applySpawnActionRow(e.RequesterSessionID, e.TargetSessionID, e.ResultSessionID, e.OriginThreadID, spawnParents, spawnOriginThreads)
		}
	}
}

func (rt *Router) loadRelevantThreadNodes(ctx context.Context, reqTIDs, openSessionIDs, openAgentIDs []int64) (map[int64]*threadActivityNode, map[string][]int64, bool) {
	threadsByID := make(map[int64]*threadActivityNode)
	threadsByKey := make(map[string][]int64)

	// The recursive arm pulls in the open refers_to ancestors of every relevant thread,
	// with or without agent participants (UNION deduplicates, cycles cannot loop).
	rows, err := rt.deps.Messaging.ListRelevantThreadNodes(ctx, reqTIDs, openSessionIDs, openAgentIDs)
	if err != nil {
		return threadsByID, threadsByKey, false
	}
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
	return threadsByID, threadsByKey, true
}

// computeThreadsWorkingState computes direct and transitive working-agent state
// for the requested thread IDs in a bounded number of batched queries (no N+1).
// If threadIDs is empty and includeAllOpen is false, it returns an empty map.
// When includeAllOpen is true, it returns the working state for all open threads
// reached by any currently busy session.
func (rt *Router) computeThreadsWorkingState(ctx context.Context, viewerUserID int64, threadIDs []int64, includeAllOpen bool) map[int64]threadWorkingState {
	out := make(map[int64]threadWorkingState)
	if rt.deps.Messaging == nil || rt.deps.Ephemeral == nil {
		return out
	}
	if !includeAllOpen && len(threadIDs) == 0 {
		return out
	}

	now := rt.deps.Clock.Now().UTC()

	openSessions, openSessionIDs, openAgentIDSet := rt.loadOpenActivitySessions(ctx, viewerUserID)
	if len(openSessionIDs) == 0 {
		return out
	}

	presMap, err := rt.deps.Ephemeral.GetPresences(ctx, openSessionIDs)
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
	rt.loadSpawnActionEdges(ctx, openSessionIDs, spawnParents, spawnOriginThreads)

	// Collect all open threads relevant to the requested IDs or participating open sessions.
	openAgentIDs := make([]int64, 0, len(openAgentIDSet))
	for aid := range openAgentIDSet {
		openAgentIDs = append(openAgentIDs, aid)
	}
	reqTIDs := collectRelevantThreadIDs(threadIDs, spawnOriginThreads)

	threadsByID, threadsByKey, loaded := rt.loadRelevantThreadNodes(ctx, reqTIDs, openSessionIDs, openAgentIDs)
	if !loaded {
		return out
	}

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
		states:             make(map[int64]*threadWorkingState),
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

type workingThreadStateJSON struct {
	HasWorkingAgent     bool     `json:"has_working_agent"`
	Direct              bool     `json:"direct"`
	Via                 *string  `json:"via"`
	WorkingAgents       []string `json:"working_agents"`
	HasBackgroundJob    bool     `json:"has_background_job"`
	BackgroundJobAgents []string `json:"background_job_agents"`
}

// visibleWorkingThreadsJSON returns a JSON-ready map of thread_id -> working state
// restricted to open threads visible to actor, used by GET /api/v3/activity so live
// polling and SSE refreshes keep transitive working indicators accurate without
// leaking private threads across users.
func (rt *Router) visibleWorkingThreadsJSON(ctx context.Context, actor domain.Actor) map[string]workingThreadStateJSON {
	out := make(map[string]workingThreadStateJSON)
	if rt.deps.Messaging == nil {
		return out
	}
	workingMap := rt.computeThreadsWorkingState(ctx, actor.UserID, nil, true)
	if len(workingMap) == 0 {
		return out
	}
	tids := make([]int64, 0, len(workingMap))
	for tid := range workingMap {
		tids = append(tids, tid)
	}
	visibleIDs, err := rt.deps.Messaging.FilterVisibleOpenThreads(ctx, tids, actor.PlatformAdmin, actor.UserID)
	if err != nil {
		return out
	}
	for _, tid := range visibleIDs {
		if st, ok := workingMap[tid]; ok && (st.HasWorkingAgent || st.HasBackgroundJob) {
			out[strconv.FormatInt(tid, 10)] = workingThreadStateJSON{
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
