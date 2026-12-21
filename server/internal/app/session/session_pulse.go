package session

import (
	"context"
	sessionports "odea/server/internal/ports/session"
)

// PulseSnapshot aggregates the durable agent, thread-link, ended-session,
// open-session, and launch-lineage rows required by the pulse endpoint.
type PulseSnapshot struct {
	Agents              []sessionports.PulseAgentRow
	MachineIDs          []int64
	ThreadPairs         []sessionports.PulseAgentThreadPair
	ThreadIDs           []int64
	EndedPairs          []sessionports.PulseAgentSessionPair
	EndedSessionIDs     []int64
	OpenSessionsByAgent map[int64][]sessionports.PulseOpenSessionRow
	AllOpenSessionIDs   []int64
	SessionAncestors    []sessionports.PulseSessionAncestorRow
}

// GetPulseSnapshot loads visible agents and batch-loads their thread links,
// ended sessions, open sessions, and launch lineage using best-effort secondary
// reads matching the legacy pulse handler.
func (s *Service) GetPulseSnapshot(ctx context.Context, platformAdmin bool, userID int64) (PulseSnapshot, error) {
	agents, err := s.stores.Pulse.ListPulseAgents(ctx, platformAdmin, userID)
	if err != nil {
		return PulseSnapshot{}, err
	}
	snap := PulseSnapshot{
		Agents:              agents,
		OpenSessionsByAgent: make(map[int64][]sessionports.PulseOpenSessionRow),
	}
	if len(agents) == 0 {
		return snap, nil
	}

	agentIDs, machineIDs := collectPulseAgentAndMachineIDs(agents)
	snap.MachineIDs = machineIDs

	if pairs, err := s.stores.Pulse.ListPulseAgentThreadPairs(ctx, agentIDs, platformAdmin, userID); err == nil && len(pairs) > 0 {
		snap.ThreadPairs = pairs
		snap.ThreadIDs = make([]int64, 0, len(pairs))
		for _, p := range pairs {
			snap.ThreadIDs = append(snap.ThreadIDs, p.ThreadID)
		}
	}

	if pairs, err := s.stores.Pulse.ListPulseEndedSessionPairs(ctx, agentIDs, platformAdmin, userID); err == nil && len(pairs) > 0 {
		snap.EndedPairs = pairs
		snap.EndedSessionIDs = make([]int64, 0, len(pairs))
		for _, p := range pairs {
			snap.EndedSessionIDs = append(snap.EndedSessionIDs, p.SessionID)
		}
	}

	if openRows, err := s.stores.Pulse.ListPulseOpenSessions(ctx, agentIDs, platformAdmin, userID); err == nil && len(openRows) > 0 {
		snap.AllOpenSessionIDs = make([]int64, 0, len(openRows))
		for _, row := range openRows {
			snap.OpenSessionsByAgent[row.AgentID] = append(snap.OpenSessionsByAgent[row.AgentID], row)
			snap.AllOpenSessionIDs = append(snap.AllOpenSessionIDs, row.SessionID)
		}
		snap.SessionAncestors = s.loadPulseSessionLineage(ctx, openRows, platformAdmin, userID)
	}

	return snap, nil
}

// ListPulseLaunchThreads loads id, subject, and goal for pre-filtered readable thread IDs.
func (s *Service) ListPulseLaunchThreads(ctx context.Context, threadIDs []int64) ([]sessionports.PulseLaunchThreadRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.Pulse.ListPulseLaunchThreads(ctx, threadIDs)
}

func (s *Service) loadPulseSessionLineage(
	ctx context.Context,
	openRows []sessionports.PulseOpenSessionRow,
	platformAdmin bool,
	userID int64,
) []sessionports.PulseSessionAncestorRow {
	seedIDs := make([]int64, 0, len(openRows)*2)
	seenSeed := make(map[int64]bool, len(openRows)*2)
	addSeed := func(id int64) {
		if id > 0 && !seenSeed[id] {
			seenSeed[id] = true
			seedIDs = append(seedIDs, id)
		}
	}
	for _, r := range openRows {
		addSeed(r.SessionID)
		if r.LaunchRequesterSessID != nil {
			addSeed(*r.LaunchRequesterSessID)
		}
	}
	if len(seedIDs) == 0 {
		return nil
	}
	ancestors, err := s.stores.Pulse.ListPulseSessionAncestors(ctx, seedIDs, platformAdmin, userID)
	if err != nil || len(ancestors) == 0 {
		return nil
	}
	loaded := make(map[int64]bool, len(ancestors))
	for _, a := range ancestors {
		loaded[a.SessionID] = true
	}
	var extraSeeds []int64
	for _, a := range ancestors {
		if a.LaunchRequesterSessID != nil && *a.LaunchRequesterSessID > 0 && !loaded[*a.LaunchRequesterSessID] {
			loaded[*a.LaunchRequesterSessID] = true
			extraSeeds = append(extraSeeds, *a.LaunchRequesterSessID)
		}
	}
	if len(extraSeeds) > 0 {
		if extra, err := s.stores.Pulse.ListPulseSessionAncestors(ctx, extraSeeds, platformAdmin, userID); err == nil {
			ancestors = append(ancestors, extra...)
		}
	}
	return ancestors
}

func collectPulseAgentAndMachineIDs(agents []sessionports.PulseAgentRow) ([]int64, []int64) {
	agentIDs := make([]int64, 0, len(agents))
	machineIDs := make(map[int64]struct{}, len(agents))
	machineList := make([]int64, 0, len(agents))
	for _, a := range agents {
		agentIDs = append(agentIDs, a.ID)
		if a.MachineID > 0 {
			if _, ok := machineIDs[a.MachineID]; !ok {
				machineIDs[a.MachineID] = struct{}{}
				machineList = append(machineList, a.MachineID)
			}
		}
	}
	return agentIDs, machineList
}
