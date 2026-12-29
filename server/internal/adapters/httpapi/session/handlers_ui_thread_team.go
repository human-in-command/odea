package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (h *Handler) handleUIThreadTeam(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if h.deps.AuthorizeThreadRead == nil {
		httpx.WriteError(writer, request, h.deps.Logger, errors.New("thread team: thread access check is not configured"))
		return
	}
	if err := h.deps.AuthorizeThreadRead(request.Context(), actor, threadID); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.requireSessionService(writer, request) {
		return
	}
	snap, err := h.deps.Sessions.GetThreadTeamSnapshot(request.Context(), actor.UserID, threadID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, fmt.Errorf("read the thread team: %w", err))
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, h.assembleThreadTeam(request.Context(), actor, snap))
}

func (h *Handler) assembleThreadTeam(ctx context.Context, actor domain.Actor, snap sessionapp.ThreadTeamSnapshot) apiv3.ThreadLaunches {
	now := h.deps.Clock.Now().UTC()
	unread := sessionapp.NewUnreadParts(h.deps.Logger)
	pulse := snap.Pulse

	var presences map[int64]ports.SessionPresence
	if h.deps.HasOrchestration && len(pulse.AllOpenSessionIDs) > 0 {
		presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, pulse.AllOpenSessionIDs)
	}
	outages := h.reads().LoadActiveToolOutages(ctx, pulse.MachineIDs, now)
	readings := h.reads().LoadAnswerReadings(ctx, pulse.AllOpenSessionIDs)
	_, projects, callerProject := h.loadPulseSessionProjects(ctx, actor, pulse.AllOpenSessionIDs, unread)

	built := pulseBuiltState{
		sessProjects:  projects,
		callerProject: callerProject,
		liveStates:    make(map[int64]domain.SessionState, len(pulse.AllOpenSessionIDs)),
		keptSessions:  make(map[int64]bool, len(pulse.AllOpenSessionIDs)),
	}
	tools := make(map[int64]string, len(pulse.AllOpenSessionIDs))
	owned := make(map[int64]bool, len(pulse.AllOpenSessionIDs))
	for _, agent := range pulse.Agents {
		isOwned := agent.OwnerUserID == actor.UserID
		_, hasOutage := outages[httpx.ToolOutageKey{
			MachineID: agent.MachineID,
			Tool:      strings.ToLower(strings.TrimSpace(agent.AgentType)),
		}]
		for _, row := range pulse.OpenSessionsByAgent[agent.ID] {
			_, state := buildPulseSessionJSON(row, pulseSessionContext{
				now: now, isOwned: isOwned, agentType: agent.AgentType, machineID: agent.MachineID,
				hasOutage: hasOutage, presences: presences, deliveryStates: readings,
			})
			built.liveStates[row.SessionID] = state
			built.keptSessions[row.SessionID] = true
			tools[row.SessionID] = agent.AgentType
			owned[row.SessionID] = isOwned
		}
	}

	trees := h.assemblePulseTrees(ctx, actor, apiv3.PulseScopeAll, "", pulse, built, unread)
	members := slices.Clone(snap.Members)
	for i := range members {
		members[i].Tool = tools[members[i].SessionID]
		if !owned[members[i].SessionID] {
			members[i].Level = ""
		}
	}
	team := domain.BuildThreadTeam(trees.Trees, members)
	team.Unread = append(pulse.Unread, unread.List()...)
	return team
}
