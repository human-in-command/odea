package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestAPlanSaysWhichSeatsSleepThroughOrdinaryMessages(t *testing.T) {
	thread := PlanThread{Key: "daily", Participants: []PlanParticipant{
		{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent, WokenByAll: true},
		{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantPresent},
		{Party: PlanPartySeat, Seat: "lead", Entry: PlanParticipantMayEnter},
	}}
	rule := thread.WakeRuleOf(map[SeatKey][]int64{"desk": {1, 2}, "night": {3, 4}, "lead": {5}, "other": {6}})
	if wanted := (PlanWakeRule{Sessions: []int64{1, 2, 5, 3, 4, 6}, Quiet: []int64{5, 3, 4}}); !reflect.DeepEqual(rule, wanted) {
		t.Errorf("rule = %+v, want %+v", rule, wanted)
	}
	plan := StructurePlan{Threads: []PlanThread{thread, {Key: "open"}}}
	for seat, wanted := range map[SeatKey][]PlanThreadKey{"desk": nil, "night": {"daily"}, "lead": {"daily"}, "other": nil} {
		if got := plan.ThreadsQuietToSeat(seat); !reflect.DeepEqual(got, wanted) {
			t.Errorf("threads quiet to %s = %v, want %v", seat, got, wanted)
		}
	}
}

func TestWhoEntersAThreadTakesTheSettingOfItsParty(t *testing.T) {
	quiet := []PlanParticipant{{Party: PlanPartySeat, Seat: "desk"}, {Party: PlanPartyOwnerAgents, WokenByAll: true}, {Party: PlanPartyOutside}}
	for _, kind := range []StructureObject{StructureObjectThread, StructureObjectTemplate} {
		entry := PlanThreadEntry{OwnerUserID: 1, Kind: kind, Key: "daily"}
		thread := []PlanThread{{Key: "daily", Participants: quiet}}
		if kind == StructureObjectTemplate {
			entry.Plan.Templates = thread
		} else {
			entry.Plan.Threads = thread
		}
		for name, tried := range map[string]struct {
			held    SeatKey
			account int64
			quiet   bool
		}{
			"a seat left asleep":             {"desk", 1, true},
			"a seat that is not named":       {"night", 1, false},
			"another agent of the owner":     {"", 1, false},
			"an agent of another account":    {"", 2, true},
			"a seat never speaks for others": {"desk", 2, true},
		} {
			entry.HeldSeat = tried.held
			rule := entry.WakeRuleOf(tried.account, 9)
			if !reflect.DeepEqual(rule.Sessions, []int64{9}) || (len(rule.Quiet) == 1) != tried.quiet {
				t.Errorf("%s in a %s: %+v, want quiet %v", name, kind, rule, tried.quiet)
			}
		}
	}
}

func TestATemplateLeavesAsleepEverySessionOfAQuietSeat(t *testing.T) {
	opener := reviewOpener()
	for index := range opener.Version.Plan.Templates[0].Participants {
		participant := &opener.Version.Plan.Templates[0].Participants[index]
		participant.WokenByAll = participant.Seat != "reader"
	}
	opening, err := opener.OpenFrom("review", "", []int64{20}, time.Now())
	if err != nil || !reflect.DeepEqual(opening.WakeRule.Quiet, []int64{20, 21, 22}) {
		t.Errorf("quiet = %v, %v, want the readers, named or not", opening.WakeRule.Quiet, err)
	}
}
