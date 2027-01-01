package domain

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

type replayLineage struct {
	id         int64
	seat       SeatKey
	launchedBy int64
	relays     []RecordedSession
	periods    []replayPeriod
}

type replayLineages struct {
	agents    map[int64]RecordedAgent
	byID      map[int64]*replayLineage
	ofSession map[int64]int64
	bases     map[int64]SeatKey
	crew      *[]replayCrewSpan
}

type replayCrewSpan struct {
	lineage *replayLineage
	replayPeriod
}

func newReplayLineages(activity RecordedActivity) replayLineages {
	lineages := replayLineages{
		agents: map[int64]RecordedAgent{}, byID: map[int64]*replayLineage{},
		ofSession: map[int64]int64{}, bases: map[int64]SeatKey{}, crew: &[]replayCrewSpan{},
	}
	for _, agent := range activity.Agents {
		lineages.agents[agent.ID] = agent
	}
	sessions := slices.Clone(activity.Sessions)
	slices.SortFunc(sessions, func(left, right RecordedSession) int {
		return cmp.Or(left.StartedAt.Compare(right.StartedAt), cmp.Compare(left.ID, right.ID))
	})
	for _, session := range sessions {
		lineage := lineages.byID[session.Lineage]
		if lineage == nil {
			lineage = &replayLineage{id: session.Lineage}
			lineages.byID[session.Lineage] = lineage
		}
		lineage.relays = append(lineage.relays, session)
		lineages.ofSession[session.ID] = session.Lineage
	}
	launches := replayLaunchMoments(activity.Gestures)
	for _, lineage := range lineages.byID {
		lineage.periods = replayPeriods(lineage.relays, launches)
		lineage.launchedBy = lineages.ofSession[lineage.relays[0].LaunchedBy]
	}
	return lineages
}

func (lineages replayLineages) byCode(code string) *replayLineage {
	for _, lineage := range lineages.byID {
		if slices.ContainsFunc(lineage.relays, func(relay RecordedSession) bool { return relay.Code == code }) {
			return lineage
		}
	}
	return nil
}

func (lineage *replayLineage) end() time.Time {
	return lineage.periods[len(lineage.periods)-1].end
}

func (lineage *replayLineage) isAlive(moment time.Time) bool {
	return slices.ContainsFunc(lineage.periods, func(period replayPeriod) bool {
		return !moment.Before(period.start) && !period.isOver(moment)
	})
}

func (lineage *replayLineage) isStillPresent(entered, moment time.Time) bool {
	hasLeft := slices.ContainsFunc(lineage.periods, func(period replayPeriod) bool {
		return !period.isOver(entered) && period.isOver(moment)
	})
	return !hasLeft && lineage.isAlive(moment)
}

func (lineage *replayLineage) relayAt(moment time.Time) RecordedSession {
	current := lineage.relays[0]
	for _, relay := range lineage.relays[1:] {
		if moment.IsZero() || !relay.StartedAt.After(moment) {
			current = relay
		}
	}
	return current
}

func (lineages replayLineages) apply(gesture RecordedGesture) {
	lineage := lineages.byID[lineages.ofSession[gesture.Target.Session]]
	if gesture.Kind != StructureGestureChangeLevel || lineage == nil {
		return
	}
	for index := range lineage.relays {
		if lineage.relays[index].ID == gesture.Target.Session {
			lineage.relays[index].Level = gesture.Level
		}
	}
}

func (lineage *replayLineage) agentAt(moment time.Time) int64 { return lineage.relayAt(moment).Agent }

func (lineages replayLineages) baseSeat(id int64) SeatKey { return lineages.bases[id] }

func (lineages replayLineages) placeUnderSeats() {
	for _, id := range slices.Sorted(maps.Keys(lineages.byID)) {
		if base := lineages.seatAbove(id); base != "" {
			lineage := lineages.byID[id]
			lineages.bases[id] = base
			for _, period := range lineage.periods {
				*lineages.crew = append(*lineages.crew, replayCrewSpan{lineage, period})
			}
		}
	}
}

func (lineages replayLineages) seatAbove(id int64) SeatKey {
	visited := map[int64]bool{}
	for lineage := lineages.byID[id]; lineage != nil && !visited[lineage.id]; lineage = lineages.byID[lineage.launchedBy] {
		if lineage.seat != "" {
			return lineage.seat
		}
		visited[lineage.id] = true
	}
	return ""
}

func (lineages replayLineages) sessionsAt(moment time.Time, launched int64) []CrewSession {
	var sessions []CrewSession
	for _, span := range *lineages.crew {
		lineage := span.lineage
		if moment.Before(span.asked) || span.isOver(moment) || (lineage.id == launched && moment.Before(span.start)) {
			continue
		}
		session := CrewSession{
			Lineage: lineage.id, Seat: lineage.seat, LaunchedBy: lineage.launchedBy,
			Level: lineage.relayAt(moment).Level, CanAnswer: true,
		}
		if session.Seat == "" {
			session.Under = lineages.baseSeat(lineage.id)
			if launcher := lineages.byID[lineage.launchedBy]; launcher != nil {
				session.Ceiling = launcher.relayAt(lineage.relays[0].StartedAt).Level
			}
		}
		sessions = append(sessions, session)
	}
	return sessions
}

func (lineages replayLineages) member(actor RecordedActor) CrewMember {
	if lineage := lineages.byID[lineages.ofSession[actor.Session]]; lineage != nil {
		account := lineages.agents[lineage.agentAt(time.Time{})].Account
		if lineage.seat != "" {
			return CrewMember{Party: PlanPartySeat, Seat: lineage.seat, Account: account, Lineage: lineage.id}
		}
		return CrewMember{Party: PlanPartyOwnerAgents, Account: account, Lineage: lineage.id}
	}
	agent := lineages.agents[actor.Agent]
	switch {
	case agent.IsPerson:
		return CrewMember{Party: PlanPartyOwner, Account: agent.Account}
	case agent.IsGuest:
		return CrewMember{Party: PlanPartyOutside, Guest: agent.ID}
	}
	return CrewMember{}
}

func (lineages replayLineages) identify(actor RecordedActor, thread *replayThread, moment time.Time) CrewMember {
	if known := lineages.member(actor); known != (CrewMember{}) || actor.Agent == 0 {
		return known
	}
	var alive, present []CrewMember
	for _, lineage := range lineages.byID {
		if !lineage.isAlive(moment) || lineage.agentAt(moment) != actor.Agent {
			continue
		}
		member := lineages.member(RecordedActor{Session: lineage.relays[0].ID})
		alive = append(alive, member)
		if thread != nil && thread.holds(lineage, moment) {
			present = append(present, member)
		}
	}
	switch {
	case len(alive) == 1:
		return alive[0]
	case len(present) == 1:
		return present[0]
	}
	return CrewMember{}
}

func (lineages replayLineages) withoutSeat(since, until time.Time) []StructureReplaySession {
	var sessions []StructureReplaySession
	for id, lineage := range lineages.byID {
		base := lineages.baseSeat(id)
		wasAlive := slices.ContainsFunc(lineage.periods, func(period replayPeriod) bool {
			return period.start.Before(until) && !period.isOver(since)
		})
		if lineage.seat == "" && base != "" && wasAlive {
			code := lineage.relays[len(lineage.relays)-1].Code
			sessions = append(sessions, StructureReplaySession{Code: code, LaunchedBy: base})
		}
	}
	slices.SortFunc(sessions, func(left, right StructureReplaySession) int {
		return cmp.Or(cmp.Compare(left.LaunchedBy, right.LaunchedBy), cmp.Compare(left.Code, right.Code))
	})
	return sessions
}
