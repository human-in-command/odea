package domain

import "slices"

type StructureGesture struct {
	Kind              StructureGestureKind
	By                CrewMember
	Target            CrewMember
	Self              bool
	Thread            CrewThread
	Template          PlanThreadKey
	Named             []CrewMember
	Level             CognitiveLevel
	DeferUnknownLevel bool
}

func (gesture StructureGesture) subject() CrewMember {
	if gesture.Target == (CrewMember{}) {
		return gesture.By
	}
	return gesture.Target
}

func (gesture StructureGesture) wakesOnlyItself() bool {
	if gesture.Self {
		return true
	}
	if gesture.Target != (CrewMember{}) {
		return gesture.By.isSame(gesture.Target)
	}
	return gesture.Thread.has(gesture.By) && !slices.ContainsFunc(gesture.Thread.Present, func(present CrewMember) bool {
		return present.Party != PlanPartyOwner && !present.isSame(gesture.By)
	})
}
