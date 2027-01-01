package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestOnlyTheOwnerAndTheCrewSeeAnOrigin(t *testing.T) {
	origin := StructureOrigin{CrewID: 3, StructureID: 2, Version: 1, Kind: StructureObjectThread, Key: "daily"}
	readings := func(holdsSeat bool) []StructureOriginReading {
		audience := CrewAudience{OwnerUserID: 1, HoldsSeat: holdsSeat}
		return []StructureOriginReading{{Origin: origin, Audience: audience}, {Origin: origin, Audience: audience, WakeupNumber: 4}}
	}
	for name, reader := range map[string]struct {
		actor     Actor
		holdsSeat bool
		want      bool
	}{
		"the owner":                   {Actor{Kind: ActorOperator, UserID: 1}, false, true},
		"a session of the crew":       {Actor{Kind: ActorSession, UserID: 1, SessionID: 5}, true, true},
		"a session outside the crew":  {Actor{Kind: ActorSession, UserID: 1, SessionID: 5}, false, false},
		"another account":             {Actor{Kind: ActorOperator, UserID: 2}, false, false},
		"an agent of another account": {Actor{Kind: ActorSession, UserID: 2, SessionID: 5}, true, false},
		"a guest":                     {Actor{Kind: ActorGateway, UserID: 1}, true, false},
	} {
		shown := OriginsShownTo(readings(reader.holdsSeat), reader.actor)
		if (shown.Thread != nil) != reader.want || (shown.Wakeups[4] != nil) != reader.want {
			t.Errorf("%s sees %+v, want shown = %v", name, shown, reader.want)
		}
	}
	if shown := (*StructureOrigin)(nil).Shown(); shown != nil {
		t.Errorf("a thread without a structure shows %+v", shown)
	}
	for _, kind := range []StructureObject{StructureObjectSeat, StructureObjectThread, StructureObjectTemplate} {
		if shown := (&StructureOrigin{Kind: kind}).Shown(); !shown.Kind.Valid() {
			t.Errorf("kind %q is not in the contract", kind)
		}
	}
	var constraints []string
	for _, constraint := range AllSeatConstraints() {
		constraints = append(constraints, string(constraint))
	}
	for _, constraint := range AllPlanThreadConstraints() {
		constraints = append(constraints, string(constraint))
	}
	if len(constraints) != len(apiv3.AllStructureOriginConstraints()) {
		t.Errorf("%d settings of a plan, %d in the contract", len(constraints), len(apiv3.AllStructureOriginConstraints()))
	}
	for _, constraint := range constraints {
		if shown := (&StructureOrigin{Constraint: constraint}).Shown(); !shown.Constraint.Valid() {
			t.Errorf("setting %q is not in the contract", constraint)
		}
	}
}
