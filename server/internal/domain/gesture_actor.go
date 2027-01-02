package domain

import (
	"cmp"
	"time"
)

type GestureActor struct {
	Asked    RecordedActor
	Session  int64
	Account  int64
	Lineage  int64
	IsPerson bool
	IsGuest  bool
	Hold     SeatHold
	Address  string
	Since    time.Time
}

func (actor GestureActor) memberOf(crewID int64) CrewMember {
	isHolder := actor.Hold.CrewID == crewID && actor.Hold.Seat != ""
	switch {
	case actor.IsPerson:
		return CrewMember{Party: PlanPartyOwner, Account: actor.Account}
	case actor.IsGuest:
		return CrewMember{Party: PlanPartyOutside, Guest: actor.Asked.Agent}
	case isHolder:
		return CrewMember{Party: PlanPartySeat, Seat: actor.Hold.Seat, Account: actor.Account, Lineage: actor.Lineage}
	case actor.Asked == (RecordedActor{}):
		return CrewMember{}
	}
	return CrewMember{Party: PlanPartyOwnerAgents, Account: actor.Account, Lineage: actor.Lineage}
}

func GestureAddress(actor GestureActor, name, machine, code, login string) string {
	switch {
	case actor.IsPerson:
		return FormatHumanHandle(login)
	case name == "", machine == "":
		return ""
	case code == "":
		return name + "@" + machine
	}
	return name + "@" + machine + "#" + code
}

func (actor GestureActor) seatIn(crewID int64) SeatKey {
	if actor.Hold.CrewID != crewID {
		return ""
	}
	return cmp.Or(actor.Hold.Seat, actor.Hold.CountsFor)
}
