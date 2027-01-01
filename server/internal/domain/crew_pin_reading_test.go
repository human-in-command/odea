package domain

import "testing"

func TestWhoReadsThroughAPin(t *testing.T) {
	owner, agent := Actor{Kind: ActorOperator, UserID: 1}, Actor{Kind: ActorSession, UserID: 1, SessionID: 5}
	open := CrewPinReading{DocumentID: 9, Audience: CrewAudience{OwnerUserID: 1, HoldsSeat: true}, IsKept: true, IsReadByOwner: true, TakesPart: true}
	with := func(change func(*CrewPinReading)) CrewPinReading {
		changed := open
		change(&changed)
		return changed
	}
	for name, reader := range map[string]struct {
		reading CrewPinReading
		actor   Actor
		want    bool
	}{
		"an agent in its seat and in the thread": {open, agent, true},
		"the owner":                              {with(func(r *CrewPinReading) { r.Audience.HoldsSeat, r.TakesPart = false, false }), owner, true},
		"an agent without a seat":                {with(func(r *CrewPinReading) { r.Audience.HoldsSeat = false }), agent, false},
		"an agent that left the thread":          {with(func(r *CrewPinReading) { r.TakesPart = false }), agent, false},
		"a thread out of the plan":               {with(func(r *CrewPinReading) { r.IsKept = false }), agent, false},
		"a thread out of the plan, the owner":    {with(func(r *CrewPinReading) { r.IsKept = false }), owner, false},
		"an owner who no longer reads":           {with(func(r *CrewPinReading) { r.IsReadByOwner = false }), agent, false},
		"an agent of another account":            {open, Actor{Kind: ActorSession, UserID: 2, SessionID: 5}, false},
		"another person":                         {open, Actor{Kind: ActorOperator, UserID: 2}, false},
		"a guest":                                {open, Actor{Kind: ActorGateway, GatewayThreadID: 3}, false},
		"a guest under the account":              {open, Actor{Kind: ActorGateway, UserID: 1, GatewayThreadID: 3}, false},
		"nobody":                                 {CrewPinReading{IsKept: true, IsReadByOwner: true}, Actor{Kind: ActorOperator}, false},
	} {
		if got := reader.reading.IsOpenTo(reader.actor); got != reader.want {
			t.Errorf("%s: open = %v, want %v", name, got, reader.want)
		}
	}
	if got := OpenCrewPins([]CrewPinReading{open, open, with(func(r *CrewPinReading) { r.DocumentID, r.IsKept = 8, false })}, agent); len(got) != 1 || got[0].DocumentID != 9 {
		t.Errorf("open pins = %+v, want document 9 once", got)
	}
}
