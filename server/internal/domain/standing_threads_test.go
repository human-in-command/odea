package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestSettleStandingThreads(t *testing.T) {
	linkedAt := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	plan := StructurePlan{
		Threads:   []PlanThread{{Key: "daily"}, {Key: "alerts"}},
		Templates: []PlanThread{{Key: "review"}},
	}
	known := []CrewThreadOrigin{
		{ThreadID: 1, Kind: StructureObjectThread, Key: "daily", IsKept: true},
		{ThreadID: 2, Kind: StructureObjectThread, Key: "gone", IsKept: true},
		{ThreadID: 3, Kind: StructureObjectThread, Key: "alerts"},
		{ThreadID: 4, Kind: StructureObjectTemplate, Key: "review"},
		{ThreadID: 5, Kind: StructureObjectThread, Key: "linked_gone", IsKept: true, LinkedAt: &linkedAt},
		{ThreadID: 6, Kind: StructureObjectThread, Key: "closed_gone", IsKept: true, IsClosed: true},
		{ThreadID: 7, Kind: StructureObjectTemplate, Key: "review", IsClosed: true},
	}
	change := plan.SettleStandingThreads(known)
	if len(change.Opened) != 1 || change.Opened[0].Key != "alerts" ||
		!reflect.DeepEqual(change.Left, []int64{2, 5, 6}) ||
		!reflect.DeepEqual(change.Close, []int64{2}) ||
		!reflect.DeepEqual(change.Detach, []int64{5}) {
		t.Errorf("change = %+v", change)
	}
	kept := plan
	kept.Seats = []Seat{{Key: "desk"}}
	move := CrewMove{After: StructureSnapshot{Structure: Structure{Plan: kept}}}
	move.Before.Structure.Plan.Seats = kept.Seats
	move.Before.Structure.Plan.Threads = []PlanThread{
		{Key: "gone", Name: "Gone", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}}},
		{Key: "linked_gone", Name: "Log", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}}},
	}
	wait := CrewWait{Move: move.WithLinkedThreads(known)}
	if line := wait.whatGoes("desk", false); line != `What goes: the thread "Gone" closes; the thread "Log" leaves the plan and stays open.` {
		t.Errorf("line = %s", line)
	}
	if left := wait.ThreadsLeft("desk"); !reflect.DeepEqual(left, []PlanThreadKey{"gone"}) {
		t.Errorf("left = %v", left)
	}
	if staying := ThreadsStayingOpen([]CrewMove{wait.Move}); !reflect.DeepEqual(staying, []string{"Log"}) {
		t.Errorf("staying = %v", staying)
	}
	wait.Move.ClosedLinked = []PlanThreadKey{"linked_gone"}
	if line := wait.whatGoes("desk", false); line != `What goes: the thread "Gone" closes; the thread "Log" leaves the plan.` {
		t.Errorf("closed line = %s", line)
	}
	if staying := ThreadsStayingOpen([]CrewMove{wait.Move}); len(staying) != 0 {
		t.Errorf("closed staying = %v", staying)
	}
	dissolved := SettleDissolvedThreads(known)
	if len(dissolved.Opened) != 0 ||
		!reflect.DeepEqual(dissolved.Left, []int64{1, 2, 5, 6}) ||
		!reflect.DeepEqual(dissolved.Close, []int64{1, 2, 4}) ||
		!reflect.DeepEqual(dissolved.Detach, []int64{5}) {
		t.Errorf("dissolved = %+v", dissolved)
	}
}
