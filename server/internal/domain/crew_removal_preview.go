package domain

import (
	"slices"
	"time"
)

type CrewRemovalPreview struct {
	CrewID            int64
	CrewName          string
	StructureID       int64
	StructureName     string
	ActiveCrewCount   int
	WaitingRemoval    bool
	StoppingSessions  []CrewRemovalSession
	FreedSessions     []CrewRemovalSession
	ClosingThreads    []CrewRemovalThread
	DetachedThreads   []CrewRemovalThread
	PendingAgreements int
	OpenRequests      int
	ScheduledWakeups  int
	OfflineMachines   []string
}

func BuildCrewRemovalPreview(crew Crew, structureName string, plan StructurePlan, facts CrewRemovalFacts, now time.Time) CrewRemovalPreview {
	preview := CrewRemovalPreview{
		CrewID:            crew.ID,
		CrewName:          crew.Name,
		StructureID:       crew.StructureID,
		StructureName:     structureName,
		ActiveCrewCount:   facts.ActiveCrewCount,
		WaitingRemoval:    facts.WaitingRemoval,
		StoppingSessions:  []CrewRemovalSession{},
		FreedSessions:     []CrewRemovalSession{},
		ClosingThreads:    []CrewRemovalThread{},
		DetachedThreads:   []CrewRemovalThread{},
		PendingAgreements: facts.PendingAgreements,
		OpenRequests:      facts.OpenRequests,
		ScheduledWakeups:  facts.ScheduledWakeups,
		OfflineMachines:   []string{},
	}
	offlineSeen := map[string]bool{}
	for _, fact := range facts.Sessions {
		session := buildRemovalSession(plan, fact, now)
		if fact.IsLaunched {
			preview.StoppingSessions = append(preview.StoppingSessions, session)
			if session.MachineOffline && session.MachineName != "" && !offlineSeen[session.MachineName] {
				offlineSeen[session.MachineName] = true
				preview.OfflineMachines = append(preview.OfflineMachines, session.MachineName)
			}
			continue
		}
		preview.FreedSessions = append(preview.FreedSessions, session)
	}
	slices.Sort(preview.OfflineMachines)
	for _, fact := range facts.Threads {
		thread := CrewRemovalThread{
			ThreadID:                fact.ThreadID,
			Subject:                 fact.Subject,
			PlanObject:              fact.PlanObject,
			PlanKey:                 fact.PlanKey,
			OpenRequests:            fact.OpenRequests,
			HasExternalParticipants: fact.HasExternalParticipants,
		}
		if fact.IsLinked {
			preview.DetachedThreads = append(preview.DetachedThreads, thread)
			continue
		}
		if fact.IsOpen {
			preview.ClosingThreads = append(preview.ClosingThreads, thread)
		}
	}
	return preview
}

func buildRemovalSession(plan StructurePlan, fact CrewRemovalSessionFact, now time.Time) CrewRemovalSession {
	state := CrewRemovalSessionActive
	switch {
	case fact.SessionID == 0:
		state = CrewRemovalSessionLaunching
	case fact.IsAsleep:
		state = CrewRemovalSessionAsleep
	}
	offline := false
	if fact.MachineName != "" {
		liveness := MachineLiveness{ConnectorSeenAt: fact.ConnectorSeenAt, SessionSeenAt: fact.SessionSeenAt}
		offline = !IsMachineOnline(liveness, now, MachineConnectorWindow, MachineSessionWindow)
	}
	return CrewRemovalSession{
		SessionID:      fact.SessionID,
		ActionID:       fact.ActionID,
		Seat:           fact.Seat,
		SeatName:       plan.NameOfSeat(fact.Seat),
		CountsFor:      fact.CountsFor,
		CountsForName:  plan.NameOfSeat(fact.CountsFor),
		Handle:         fact.Handle,
		Role:           fact.Role,
		MachineName:    fact.MachineName,
		State:          state,
		MachineOffline: offline,
		OpenRequests:   fact.OpenRequests,
	}
}
