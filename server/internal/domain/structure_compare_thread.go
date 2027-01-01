package domain

import (
	"reflect"
	"slices"
)

func comparePlanThread(before, after PlanThread) []fieldEffect {
	participants, woken := compareParticipants(before.Participants, after.Participants)
	rest := after
	rest.Name, rest.Goal, rest.Participants = before.Name, before.Goal, before.Participants
	rest.Wakeups, rest.Documents, rest.End = before.Wakeups, before.Documents, before.End
	return []fieldEffect{
		{"name", widensWhen(before.Name != after.Name)},
		{string(PlanThreadConstraintGoal), widensWhen(before.Goal != after.Goal)},
		{string(PlanThreadConstraintParticipants), participants},
		{string(PlanThreadConstraintWokenByAll), woken},
		{string(PlanThreadConstraintWakeups), widensWhen(!slices.EqualFunc(before.Wakeups, after.Wakeups, isSameWakeup))},
		{string(PlanThreadConstraintDocuments), widensWhen(!slices.Equal(before.Documents, after.Documents))},
		{string(PlanThreadConstraintEnd), compareThreadEnd(before.End, after.End)},
		{structureOtherField, widensWhen(!reflect.DeepEqual(before, rest))},
	}
}

func compareParticipants(before, after []PlanParticipant) (participants, woken StructureEffect) {
	participants, woken = StructureEffectNone, StructureEffectNone
	for _, former := range before {
		index := slices.IndexFunc(after, former.isSameParty)
		switch {
		case index < 0 && former.Entry == PlanParticipantMayEnter:
			participants = participants.and(StructureEffectTightens)
		case index < 0:
			participants = StructureEffectWidens
		default:
			next := after[index]
			woken = woken.and(widensWhen(former.WokenByAll != next.WokenByAll))
			next.WokenByAll = former.WokenByAll
			participants = participants.and(widensWhen(former != next))
		}
	}
	for _, next := range after {
		participants = participants.and(widensWhen(!slices.ContainsFunc(before, next.isSameParty)))
	}
	return participants, woken
}

func (participant PlanParticipant) isSameParty(other PlanParticipant) bool {
	return participant.Party == other.Party && participant.Seat == other.Seat
}

func isSameWakeup(before, after PlanWakeup) bool {
	if !isSameSet(before.Days, after.Days) || !isSameSet(before.Seats, after.Seats) {
		return false
	}
	after.Days, after.Seats = before.Days, before.Seats
	return reflect.DeepEqual(before, after)
}

func isSameSet[T comparable](before, after []T) bool {
	return len(before) == len(after) && !slices.ContainsFunc(before, func(value T) bool { return !slices.Contains(after, value) })
}

func compareThreadEnd(before, after PlanThreadEnd) StructureEffect {
	requiresAnswer := before.Kind == PlanThreadEndsFreely && after.Kind == PlanThreadEndsAfterAnswer
	isSameSeats := isSameSet(before.Seats, after.Seats)
	rest := after
	rest.Seats = before.Seats
	if requiresAnswer {
		rest.Kind, rest.Owner = before.Kind, before.Owner
	}
	switch {
	case !reflect.DeepEqual(before, rest):
		return StructureEffectWidens
	case requiresAnswer:
		return StructureEffectTightens
	}
	return widensWhen(!isSameSeats)
}
