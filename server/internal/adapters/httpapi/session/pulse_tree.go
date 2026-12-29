package session

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type pulseBuiltState struct {
	sessProjects  map[int64]domain.ProjectIndexRepo
	callerProject domain.ProjectIndexRepo
	liveStates    map[int64]domain.SessionState
	keptSessions  map[int64]bool
	activities    map[int64]*apiv3.PulseSessionActivity
}

type pulseVisibleLauncher struct {
	ownerUserID int64
	label       string
}

func parsePulseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func resolvePulseScopeParam(projectFilter string, allScope bool) apiv3.PulseScope {
	if strings.TrimSpace(projectFilter) != "" {
		return apiv3.PulseScopeProject
	}
	if allScope {
		return apiv3.PulseScopeAll
	}
	return apiv3.PulseScopeDefault
}

func (h *Handler) loadPulseSessionProjects(
	ctx context.Context,
	actor domain.Actor,
	openSessionIDs []int64,
	unread *sessionapp.UnreadParts,
) (map[int64]domain.SpaceSet, map[int64]domain.ProjectIndexRepo, domain.ProjectIndexRepo) {
	sessSpaces := make(map[int64]domain.SpaceSet, len(openSessionIDs))
	sessProjects := make(map[int64]domain.ProjectIndexRepo, len(openSessionIDs))
	var callerProject domain.ProjectIndexRepo

	if h.deps.ListSessionProjectRows == nil || h.deps.LoadProjectIndex == nil || actor.UserID <= 0 {
		return sessSpaces, sessProjects, callerProject
	}
	queryIDs := make([]int64, 0, len(openSessionIDs)+1)
	seen := make(map[int64]bool, len(openSessionIDs)+1)
	for _, id := range openSessionIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			queryIDs = append(queryIDs, id)
		}
	}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 && !seen[actor.SessionID] {
		seen[actor.SessionID] = true
		queryIDs = append(queryIDs, actor.SessionID)
	}
	if len(queryIDs) == 0 {
		return sessSpaces, sessProjects, callerProject
	}

	idx, idxErr := h.deps.LoadProjectIndex(ctx, actor.UserID)
	if !unread.Read(ctx, apiv3.UnreadPartProjectIndex, idxErr) {
		return httpx.UnreadableSpaces(queryIDs), sessProjects, callerProject
	}
	rows, err := h.deps.ListSessionProjectRows(ctx, queryIDs)
	if !unread.Read(ctx, apiv3.UnreadPartSessionProjects, err) {
		return httpx.UnreadableSpaces(queryIDs), sessProjects, callerProject
	}
	for _, row := range rows {
		if p, ok := httpx.ResolveSessionProject(actor.UserID, idx, row.Input, row.MachineOwner); ok {
			sessSpaces[row.SessionID] = domain.SpaceSet{
				Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
				AllSpaces: p.AllSpaces,
			}
			sessProjects[row.SessionID] = p
			if actor.Kind == domain.ActorSession && actor.SessionID == row.SessionID {
				callerProject = p
			}
		}
	}
	return sessSpaces, sessProjects, callerProject
}

func (h *Handler) assemblePulseTrees(
	ctx context.Context,
	actor domain.Actor,
	scope apiv3.PulseScope,
	projectFilter string,
	snap sessionapp.PulseSnapshot,
	built pulseBuiltState,
	unread *sessionapp.UnreadParts,
) domain.PulseTreeResult {
	if len(snap.Agents) == 0 {
		return domain.BuildPulseTreesWithScope(domain.PulseTreeInput{
			CallerUserID:     actor.UserID,
			Scope:            scope,
			ProjectFilter:    projectFilter,
			CallerProject:    built.callerProject.DisplayName,
			CallerProjectKey: built.callerProject.CanonicalKey,
		})
	}

	pubNames := h.resolvePulseForeignNames(ctx, actor.UserID, snap)
	threadsByID := h.loadPulseLaunchThreads(ctx, actor, snap, unread)
	inCallerOpenThread := h.loadPulseCallerOpenThreadSessions(ctx, actor, snap, unread)
	launchers := buildPulseVisibleLaunchers(actor.UserID, snap, pubNames)

	var sessions []domain.PulseTreeSessionInput
	for _, ar := range snap.Agents {
		for _, pr := range snap.OpenSessionsByAgent[ar.ID] {
			if !built.keptSessions[pr.SessionID] {
				continue
			}
			isOwned := ar.OwnerUserID == actor.UserID
			handle, masked := maskPulseAgentIdentity(actor.UserID, ar.OwnerUserID, ar.ID, ar.AgentType, ar.Handle, ar.Name, ar.OwnerName, pubNames)
			code := pr.Code
			if masked {
				code = ""
			}
			proj := built.sessProjects[pr.SessionID]
			sessions = append(sessions, domain.PulseTreeSessionInput{
				SessionID:             pr.SessionID,
				AgentID:               ar.ID,
				OwnerUserID:           ar.OwnerUserID,
				OwnerName:             ar.OwnerName,
				Code:                  code,
				Handle:                handle,
				Role:                  pr.Role,
				State:                 built.liveStates[pr.SessionID],
				Hibernated:            pr.Hibernated,
				Project:               proj.DisplayName,
				ProjectKey:            proj.CanonicalKey,
				ProjectSheetTitle:     proj.SheetTitle,
				RelaunchOf:            pr.RelaunchOf,
				LaunchRequesterKind:   pr.LaunchRequesterKind,
				LaunchRequesterSessID: sanitizePulseLauncherSessID(pr.LaunchRequesterSessID, launchers),
				LaunchRequesterLabel:  resolvePulseLauncherLabel(isOwned, pr.LaunchRequesterKind, pr.LaunchRequesterSessID, pr.LaunchRequesterHandle, launchers),
				HasLaunchThreadID:     pr.LaunchThreadID != nil && *pr.LaunchThreadID > 0,
				LaunchThread:          lookupPulseLaunchThread(pr.LaunchThreadID, threadsByID),
				InCallerOpenThread:    inCallerOpenThread[pr.SessionID],
				Activity:              built.activities[pr.SessionID],
			})
		}
	}

	ancestors := make([]domain.PulseTreeAncestorInput, 0, len(snap.SessionAncestors))
	for _, a := range snap.SessionAncestors {
		isOwned := a.OwnerUserID == actor.UserID
		handle, masked := maskPulseAgentIdentity(actor.UserID, a.OwnerUserID, a.AgentID, a.AgentType, a.Handle, a.AgentName, a.OwnerName, pubNames)
		code := a.Code
		if masked {
			code = ""
		}
		ancestors = append(ancestors, domain.PulseTreeAncestorInput{
			SessionID:             a.SessionID,
			OwnerUserID:           a.OwnerUserID,
			Code:                  code,
			Handle:                handle,
			RelaunchOf:            a.RelaunchOf,
			Ended:                 a.Ended,
			CanonicalSuccessorID:  a.CanonicalSuccessorID,
			LaunchRequesterKind:   a.LaunchRequesterKind,
			LaunchRequesterSessID: sanitizePulseLauncherSessID(a.LaunchRequesterSessID, launchers),
			LaunchRequesterLabel:  resolvePulseLauncherLabel(isOwned, a.LaunchRequesterKind, a.LaunchRequesterSessID, a.LaunchRequesterHandle, launchers),
			HasLaunchThreadID:     a.LaunchThreadID != nil && *a.LaunchThreadID > 0,
			LaunchThread:          lookupPulseLaunchThread(a.LaunchThreadID, threadsByID),
		})
	}

	return domain.BuildPulseTreesWithScope(domain.PulseTreeInput{
		CallerUserID:     actor.UserID,
		Scope:            scope,
		ProjectFilter:    projectFilter,
		CallerProject:    built.callerProject.DisplayName,
		CallerProjectKey: built.callerProject.CanonicalKey,
		Sessions:         sessions,
		Ancestors:        ancestors,
	})
}

func (h *Handler) loadPulseCallerOpenThreadSessions(
	ctx context.Context,
	actor domain.Actor,
	snap sessionapp.PulseSnapshot,
	unread *sessionapp.UnreadParts,
) map[int64]bool {
	out := make(map[int64]bool)
	if h.deps.Sessions == nil || len(snap.AllOpenSessionIDs) == 0 || actor.UserID <= 0 {
		return out
	}
	ids, err := h.deps.Sessions.ListPulseCallerOpenThreadSessionIDs(ctx, actor.UserID, actor.AgentID, actor.SessionID, snap.AllOpenSessionIDs)
	if !unread.Read(ctx, apiv3.UnreadPartThreadLinks, err) {
		return out
	}
	for _, id := range ids {
		if id > 0 {
			out[id] = true
		}
	}
	return out
}

func (h *Handler) resolvePulseForeignNames(ctx context.Context, viewerUserID int64, snap sessionapp.PulseSnapshot) map[int64]domain.PublicAgentName {
	var foreignIDs []int64
	sessByAgent := make(map[int64]int64)
	for _, ar := range snap.Agents {
		if isForeignPulseAgent(viewerUserID, ar.OwnerUserID, ar.AgentType) {
			foreignIDs = append(foreignIDs, ar.ID)
			if open := snap.OpenSessionsByAgent[ar.ID]; len(open) > 0 {
				sessByAgent[ar.ID] = open[0].SessionID
			}
		}
	}
	for _, a := range snap.SessionAncestors {
		if a.AgentID > 0 && isForeignPulseAgent(viewerUserID, a.OwnerUserID, a.AgentType) {
			foreignIDs = append(foreignIDs, a.AgentID)
			if _, ok := sessByAgent[a.AgentID]; !ok {
				sessByAgent[a.AgentID] = a.SessionID
			}
		}
	}
	if len(foreignIDs) == 0 {
		return nil
	}
	return h.reads().ResolvePublicAgentNames(ctx, foreignIDs, sessByAgent)
}

func isForeignPulseAgent(viewerUserID, ownerUserID int64, agentType string) bool {
	return ownerUserID != viewerUserID &&
		!domain.IsHumanAgentType(agentType) &&
		!domain.IsGuestAgentType(agentType)
}

func maskPulseAgentIdentity(
	viewerUserID, ownerUserID, agentID int64,
	agentType, rawHandle, agentName, ownerName string,
	pubNames map[int64]domain.PublicAgentName,
) (handle string, masked bool) {
	if !isForeignPulseAgent(viewerUserID, ownerUserID, agentType) {
		return rawHandle, false
	}
	if pn, ok := pubNames[agentID]; ok && strings.TrimSpace(pn.Name) != "" {
		return pn.Name, true
	}
	pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
		OwnerDisplayName: ownerName,
		AgentType:        agentType,
	})
	if strings.TrimSpace(pn.Name) != "" {
		return pn.Name, true
	}
	if n := strings.TrimSpace(agentName); n != "" {
		return n, true
	}
	return httpx.NameOnly(rawHandle), true
}

func buildPulseVisibleLaunchers(
	viewerUserID int64,
	snap sessionapp.PulseSnapshot,
	pubNames map[int64]domain.PublicAgentName,
) map[int64]pulseVisibleLauncher {
	out := make(map[int64]pulseVisibleLauncher)
	for _, ar := range snap.Agents {
		for _, pr := range snap.OpenSessionsByAgent[ar.ID] {
			handle, masked := maskPulseAgentIdentity(viewerUserID, ar.OwnerUserID, ar.ID, ar.AgentType, ar.Handle, ar.Name, ar.OwnerName, pubNames)
			label := handle
			if !masked && pr.Code != "" {
				label = handle + "#" + pr.Code
			}
			out[pr.SessionID] = pulseVisibleLauncher{ownerUserID: ar.OwnerUserID, label: label}
		}
	}
	for _, a := range snap.SessionAncestors {
		if _, exists := out[a.SessionID]; exists {
			continue
		}
		handle, masked := maskPulseAgentIdentity(viewerUserID, a.OwnerUserID, a.AgentID, a.AgentType, a.Handle, a.AgentName, a.OwnerName, pubNames)
		label := handle
		if !masked && a.Code != "" {
			label = handle + "#" + a.Code
		}
		if a.Ended && !masked {
			label += " (ended)"
		}
		out[a.SessionID] = pulseVisibleLauncher{ownerUserID: a.OwnerUserID, label: label}
	}
	return out
}

func sanitizePulseLauncherSessID(id *int64, launchers map[int64]pulseVisibleLauncher) *int64 {
	if id == nil || *id <= 0 {
		return nil
	}
	if _, ok := launchers[*id]; !ok {
		return nil
	}
	v := *id
	return &v
}

func resolvePulseLauncherLabel(
	isOwned bool,
	requesterKind string,
	requesterSessID *int64,
	requesterHandle string,
	launchers map[int64]pulseVisibleLauncher,
) string {
	switch strings.ToLower(strings.TrimSpace(requesterKind)) {
	case "human", "operator":
		if isOwned {
			if h := strings.TrimSpace(requesterHandle); h != "" {
				return h
			}
		}
		return "human"
	case "agent":
		if requesterSessID != nil && *requesterSessID > 0 {
			if l, ok := launchers[*requesterSessID]; ok {
				return l.label
			}
		}
		return ""
	default:
		return ""
	}
}

func (h *Handler) loadPulseLaunchThreads(
	ctx context.Context,
	actor domain.Actor,
	snap sessionapp.PulseSnapshot,
	unread *sessionapp.UnreadParts,
) map[int64]*apiv3.PulseLaunchThread {
	out := make(map[int64]*apiv3.PulseLaunchThread)
	if h.deps.FilterReadableThreadIDs == nil || h.deps.Sessions == nil {
		return out
	}

	seen := make(map[int64]bool)
	var candidateTIDs []int64
	addCandidate := func(tid *int64) {
		if tid != nil && *tid > 0 && !seen[*tid] {
			seen[*tid] = true
			candidateTIDs = append(candidateTIDs, *tid)
		}
	}
	for _, rows := range snap.OpenSessionsByAgent {
		for _, r := range rows {
			addCandidate(r.LaunchThreadID)
		}
	}
	for _, a := range snap.SessionAncestors {
		addCandidate(a.LaunchThreadID)
	}
	if len(candidateTIDs) == 0 {
		return out
	}

	readable, err := h.deps.FilterReadableThreadIDs(ctx, actor, 0, candidateTIDs)
	if !unread.Read(ctx, apiv3.UnreadPartLaunchThreads, err) || len(readable) == 0 {
		return out
	}
	readableTIDs := make([]int64, 0, len(readable))
	for _, tid := range candidateTIDs {
		if readable[tid] {
			readableTIDs = append(readableTIDs, tid)
		}
	}
	if len(readableTIDs) == 0 {
		return out
	}
	rows, err := h.deps.Sessions.ListPulseLaunchThreads(ctx, readableTIDs)
	if !unread.Read(ctx, apiv3.UnreadPartLaunchThreads, err) {
		return out
	}
	for _, r := range rows {
		if !readable[r.ThreadID] {
			continue
		}
		out[r.ThreadID] = &apiv3.PulseLaunchThread{
			ThreadID: r.ThreadID,
			Subject:  r.Subject,
			Goal:     r.Goal,
		}
	}
	return out
}

func lookupPulseLaunchThread(tid *int64, byID map[int64]*apiv3.PulseLaunchThread) *apiv3.PulseLaunchThread {
	if tid == nil || *tid <= 0 {
		return nil
	}
	return byID[*tid]
}

func (h *Handler) loadPulseSessionActivities(
	ctx context.Context,
	userID int64,
	now time.Time,
	snap sessionapp.PulseSnapshot,
	unread *sessionapp.UnreadParts,
) map[int64]*apiv3.PulseSessionActivity {
	out := make(map[int64]*apiv3.PulseSessionActivity)
	if h.deps.Sessions == nil || len(snap.AllOpenSessionIDs) == 0 || userID <= 0 {
		return out
	}
	startedByID := make(map[int64]time.Time, len(snap.AllOpenSessionIDs))
	for _, rows := range snap.OpenSessionsByAgent {
		for _, pr := range rows {
			startedByID[pr.SessionID] = pr.StartedAt
		}
	}
	window := domain.DefaultPulseActivityWindow
	rows, err := h.deps.Sessions.ListPulseSessionActivity(ctx, userID, snap.AllOpenSessionIDs, now.Add(-window))
	if !unread.Read(ctx, apiv3.UnreadPartSessionActivity, err) {
		return out
	}
	for _, r := range rows {
		act := domain.ComputePulseSessionActivity(now, window, domain.PulseSessionActivityInput{
			SessionID:              r.SessionID,
			StartedAt:              startedByID[r.SessionID],
			OpenThreads:            r.OpenThreads,
			ActiveOpenThreads:      r.ActiveOpenThreads,
			Interlocutors:          r.Interlocutors,
			MessagesSent:           r.MessagesSent,
			MessagesReceived:       r.MessagesReceived,
			WindowMessagesSent:     r.WindowMessagesSent,
			WindowMessagesReceived: r.WindowMessagesReceived,
		})
		out[r.SessionID] = &act
	}
	return out
}
