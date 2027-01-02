package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

type GestureSurroundings struct {
	Asked    []GestureActor
	Present  []GestureActor
	Opener   GestureActor
	Origin   CrewThreadOrigin
	Reserved int64
}

func (around GestureSurroundings) CrewsTouchedBy(asked AskedGesture) []int64 {
	touched := []int64{around.Reserved}
	for _, actor := range asked.Actors() {
		touched = append(touched, around.find(actor).Hold.CrewID)
	}
	if len(asked.TargetSeats) > 0 {
		touched = append(touched, around.Origin.CrewID)
	}
	if !asked.concernsOnlyItsActors() {
		touched = append(touched, around.Opener.Hold.CrewID, around.Origin.CrewID)
		for _, present := range around.Present {
			touched = append(touched, present.Hold.CrewID)
		}
	}
	slices.Sort(touched)
	return slices.DeleteFunc(slices.Compact(touched), func(crewID int64) bool { return crewID == 0 })
}

func (around GestureSurroundings) CrewsOfThread() []int64 {
	crews := []int64{around.Opener.Hold.CrewID, around.Origin.CrewID}
	slices.Sort(crews)
	return slices.DeleteFunc(slices.Compact(crews), func(crewID int64) bool { return crewID == 0 })
}

func (around GestureSurroundings) author(asked AskedGesture, crewID int64) CrewMember {
	if asked.Person != 0 {
		return CrewMember{Party: PlanPartyOwner, Account: asked.Person}
	}
	if asked.Machine != 0 {
		return CrewMember{Party: PlanPartyOwnerAgents, Account: asked.Machine}
	}
	return around.find(asked.By).memberOf(crewID)
}

func (around GestureSurroundings) find(asked RecordedActor) GestureActor {
	index := slices.IndexFunc(around.Asked, func(actor GestureActor) bool { return actor.Asked == asked })
	if index < 0 {
		return GestureActor{}
	}
	found := around.Asked[index]
	if found.Session != 0 || found.IsPerson || found.IsGuest {
		return found
	}
	var colleagues []GestureActor
	for _, present := range around.Present {
		if present.Asked.Agent == asked.Agent && present.Session != 0 {
			colleagues = append(colleagues, present)
		}
	}
	if len(colleagues) == 1 {
		return colleagues[0]
	}
	return found
}

func (around GestureSurroundings) targetsOf(asked AskedGesture, ownerUserID int64, plan StructurePlan) []AgreementTarget {
	var targets []AgreementTarget
	for _, touched := range slices.Concat(asked.Targets, asked.Named) {
		found := around.find(touched)
		if found.Address == "" || touched == asked.By {
			continue
		}
		target := AgreementTarget{Asked: touched, Address: found.Address}
		if !found.IsPerson && !found.IsGuest && found.Account != ownerUserID {
			target.Address, target.IsForeign = "", true
		}
		targets = append(targets, target)
	}
	for _, seat := range asked.TargetSeats {
		if seat == "" {
			continue
		}
		targets = append(targets, AgreementTarget{
			Address: fmt.Sprintf("seat %q", cmp.Or(strings.TrimSpace(plan.NameOfSeat(seat)), string(seat))),
		})
	}
	return targets
}

func (around GestureSurroundings) threadSeenBy(crewID, threadID int64) CrewThread {
	if threadID == 0 {
		return CrewThread{}
	}
	thread := CrewThread{ID: threadID, OpenedBy: around.Opener.seatIn(crewID), End: PlanThreadEnd{Kind: PlanThreadEndsFreely}}
	if around.Origin.CrewID == crewID {
		thread = around.Origin.crewThread()
	}
	for _, present := range around.Present {
		thread.Present = append(thread.Present, present.memberOf(crewID))
	}
	return thread
}

func (origin CrewThreadOrigin) crewThread() CrewThread {
	return CrewThread{ID: origin.ThreadID, Key: origin.Key, OpenedBy: origin.OpenedBy, AboveOpener: origin.AboveOpener, End: origin.End}
}
