package session

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// UnreadParts records the failed secondary reads of one answer, for the handlers
// that read after the snapshot.
type UnreadParts = shared.UnreadParts

// NewUnreadParts builds an empty record; a nil logger means slog.Default().
func NewUnreadParts(logger *slog.Logger) *UnreadParts { return shared.NewUnreadParts(logger) }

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
	Unread              []apiv3.UnreadPart
}

// A failed read of the agents or of their open sessions is an error; any other
// failed read is named in Unread.
func (s *Service) GetPulseSnapshot(ctx context.Context, userID, threadID int64) (PulseSnapshot, error) {
	agents, err := s.stores.Pulse.ListPulseAgents(ctx, userID, threadID)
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

	unread := shared.NewUnreadParts(nil)
	if pairs, err := s.stores.Pulse.ListPulseAgentThreadPairs(ctx, agentIDs, userID); unread.Read(ctx, apiv3.UnreadPartThreadLinks, err) && len(pairs) > 0 {
		snap.ThreadPairs = pairs
		snap.ThreadIDs = make([]int64, 0, len(pairs))
		for _, p := range pairs {
			snap.ThreadIDs = append(snap.ThreadIDs, p.ThreadID)
		}
	}

	if pairs, err := s.stores.Pulse.ListPulseEndedSessionPairs(ctx, agentIDs, userID); unread.Read(ctx, apiv3.UnreadPartEndedSessions, err) && len(pairs) > 0 {
		snap.EndedPairs = pairs
		snap.EndedSessionIDs = make([]int64, 0, len(pairs))
		for _, p := range pairs {
			snap.EndedSessionIDs = append(snap.EndedSessionIDs, p.SessionID)
		}
	}

	openRows, err := s.stores.Pulse.ListPulseOpenSessions(ctx, agentIDs, userID, threadID)
	if err != nil {
		return PulseSnapshot{}, fmt.Errorf("list open sessions: %w", err)
	}
	if len(openRows) > 0 {
		snap.AllOpenSessionIDs = make([]int64, 0, len(openRows))
		for _, row := range openRows {
			snap.OpenSessionsByAgent[row.AgentID] = append(snap.OpenSessionsByAgent[row.AgentID], row)
			snap.AllOpenSessionIDs = append(snap.AllOpenSessionIDs, row.SessionID)
		}
		snap.SessionAncestors = s.loadPulseSessionLineage(ctx, openRows, userID, unread)
	}

	snap.Unread = unread.List()
	return snap, nil
}

func (s *Service) ListOpenSeats(ctx context.Context, actor domain.Actor, unread *UnreadParts) []domain.OpenSeatEntry {
	seats, err := shared.ReadOpenSeats(ctx, s.stores.OpenSeats, actor)
	unread.Read(ctx, apiv3.UnreadPartOpenSeats, err)
	return seats
}

func (s *Service) ListPulseLaunchThreads(ctx context.Context, threadIDs []int64) ([]sessionports.PulseLaunchThreadRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.Pulse.ListPulseLaunchThreads(ctx, threadIDs)
}

func (s *Service) ListPulseCallerOpenThreadSessionIDs(ctx context.Context, userID, agentID, sessionID int64, openSessionIDs []int64) ([]int64, error) {
	if len(openSessionIDs) == 0 || userID <= 0 {
		return nil, nil
	}
	reader, ok := s.stores.Pulse.(sessionports.SessionPulseOpenThreadRepository)
	if !ok {
		return nil, nil
	}
	return reader.ListPulseCallerOpenThreadSessionIDs(ctx, userID, agentID, sessionID, openSessionIDs)
}

func (s *Service) ListPulseSessionActivity(ctx context.Context, userID int64, openSessionIDs []int64, windowStart time.Time) ([]sessionports.PulseSessionActivityRow, error) {
	if len(openSessionIDs) == 0 || userID <= 0 {
		return nil, nil
	}
	reader, ok := s.stores.Pulse.(sessionports.SessionPulseActivityRepository)
	if !ok {
		return nil, nil
	}
	return reader.ListPulseSessionActivity(ctx, userID, openSessionIDs, windowStart)
}

func (s *Service) ListPulseScheduledWakeups(ctx context.Context, actor domain.Actor, threadIDs []int64) ([]sessionports.PulseScheduledWakeupRow, error) {
	if s.stores.PulseWakeups == nil || len(threadIDs) == 0 {
		return nil, nil
	}
	switch actor.Kind {
	case domain.ActorSession:
		if actor.UserID <= 0 || actor.AgentID <= 0 || actor.SessionID <= 0 {
			return nil, nil
		}
	case domain.ActorOperator:
		if actor.UserID <= 0 {
			return nil, nil
		}
	default:
		return nil, nil
	}
	return s.stores.PulseWakeups.ListPulseScheduledWakeups(ctx, actor, threadIDs)
}

func (s *Service) loadPulseSessionLineage(
	ctx context.Context,
	openRows []sessionports.PulseOpenSessionRow,
	userID int64,
	unread *shared.UnreadParts,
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
	ancestors, err := s.stores.Pulse.ListPulseSessionAncestors(ctx, seedIDs, userID)
	if !unread.Read(ctx, apiv3.UnreadPartSessionLineage, err) || len(ancestors) == 0 {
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
		if extra, err := s.stores.Pulse.ListPulseSessionAncestors(ctx, extraSeeds, userID); unread.Read(ctx, apiv3.UnreadPartSessionLineage, err) {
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
