package session

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

type ThreadTeamSnapshot struct {
	Pulse   PulseSnapshot
	Members []domain.ThreadTeamMember
}

func (s *Service) GetThreadTeamSnapshot(ctx context.Context, userID, threadID int64) (ThreadTeamSnapshot, error) {
	if s.stores.ThreadTeam == nil {
		return ThreadTeamSnapshot{}, errors.New("thread team: repository is not configured")
	}
	members, err := s.stores.ThreadTeam.ListThreadTeamMembers(ctx, threadID)
	if err != nil {
		return ThreadTeamSnapshot{}, err
	}
	team := ThreadTeamSnapshot{Members: members}
	if len(members) == 0 {
		return team, nil
	}
	ids := make(map[int64]bool, len(members))
	wantedAgents := make(map[int64]bool, len(members))
	for _, member := range members {
		ids[member.SessionID] = true
		wantedAgents[member.AgentID] = true
	}

	agents, err := s.stores.Pulse.ListPulseAgents(ctx, userID, 0)
	if err != nil {
		return ThreadTeamSnapshot{}, fmt.Errorf("list team agents: %w", err)
	}
	snap := PulseSnapshot{OpenSessionsByAgent: make(map[int64][]sessionports.PulseOpenSessionRow)}
	for _, agent := range agents {
		if wantedAgents[agent.ID] {
			snap.Agents = append(snap.Agents, agent)
		}
	}
	agentIDs, machineIDs := collectPulseAgentAndMachineIDs(snap.Agents)
	snap.MachineIDs = machineIDs

	rows, err := s.stores.Pulse.ListPulseOpenSessions(ctx, agentIDs, userID, 0)
	if err != nil {
		return ThreadTeamSnapshot{}, fmt.Errorf("list team open sessions: %w", err)
	}
	for _, row := range rows {
		if ids[row.SessionID] {
			snap.OpenSessionsByAgent[row.AgentID] = append(snap.OpenSessionsByAgent[row.AgentID], row)
			snap.AllOpenSessionIDs = append(snap.AllOpenSessionIDs, row.SessionID)
		}
	}

	unread := shared.NewUnreadParts(nil)
	if len(snap.AllOpenSessionIDs) > 0 {
		openRows := make([]sessionports.PulseOpenSessionRow, 0, len(snap.AllOpenSessionIDs))
		for _, agent := range snap.Agents {
			openRows = append(openRows, snap.OpenSessionsByAgent[agent.ID]...)
		}
		snap.SessionAncestors = s.loadPulseSessionLineage(ctx, openRows, userID, unread)
	}
	snap.Unread = unread.List()
	team.Pulse = snap
	return team, nil
}
