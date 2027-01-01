package domain

import (
	"reflect"
	"slices"
	"testing"
)

func changedSupport(t *testing.T, change func(*Structure)) (before, after Structure) {
	t.Helper()
	after = supportStructure()
	change(&after)
	return supportStructure(), after
}

func TestCompareStructuresSaysWhatEachChangeDoes(t *testing.T) {
	two, five, one := 2, 5, 1
	daily := func(next *Structure) *PlanThread { return &next.Plan.Threads[1] }
	invoice := func(next *Structure) *PlanThread { return &next.Plan.Templates[0] }
	opening := func(next *Structure) *SeatThreadOpening { return seatAt(next, 1).OpensThreads }
	const tightens, widens = StructureEffectTightens, StructureEffectWidens
	covered := map[string]bool{}
	for _, tc := range []struct {
		name   string
		change func(*Structure)
		object StructureObject
		field  string
		effect StructureEffect
		back   StructureEffect
	}{
		{"purpose", func(next *Structure) { next.Purpose = "Other." }, StructureObjectStructure, "purpose", widens, widens},
		{"place", func(next *Structure) { seatAt(next, 1).Above = "other" }, StructureObjectSeat, "place", widens, widens},
		{"brief", func(next *Structure) { seatAt(next, 1).Brief = "Other." }, StructureObjectSeat, "brief", widens, widens},
		{"highest level", func(next *Structure) { seatAt(next, 1).Levels.Highest = CognitiveLevelAdvanced }, StructureObjectSeat, "levels", tightens, widens},
		{"lowest level", func(next *Structure) { seatAt(next, 1).Levels.Lowest = CognitiveLevelAdvanced }, StructureObjectSeat, "levels", widens, widens},
		{"holders", func(next *Structure) { seatAt(next, 1).HeldBy.AtMost = 1 }, StructureObjectSeat, "held_by", tightens, widens},
		{"threshold raised", func(next *Structure) { seatAt(next, 1).ReinforceAt = &five }, StructureObjectSeat, "reinforce_at", tightens, widens},
		{"threshold removed", func(next *Structure) { seatAt(next, 1).ReinforceAt = nil }, StructureObjectSeat, "reinforce_at", tightens, widens},
		{"total under", func(next *Structure) { seatAt(next, 0).SessionsUnder = &two }, StructureObjectSeat, "sessions_under", tightens, widens},
		{"total under removed", func(next *Structure) { seatAt(next, 0).SessionsUnder = nil }, StructureObjectSeat, "sessions_under", widens, tightens},
		{"total of threads", func(next *Structure) { opening(next).Total = &PlanCount{AtMost: 4} }, StructureObjectSeat, "opens_threads", tightens, widens},
		{"number of a template", func(next *Structure) { opening(next).Templates[0].AtMost = &one }, StructureObjectSeat, "opens_threads", tightens, widens},
		{"template no longer listed", func(next *Structure) { opening(next).Templates = nil }, StructureObjectSeat, "opens_threads", widens, widens},
		{"request of the outside", func(next *Structure) { opening(next).OnRequestOf = nil }, StructureObjectSeat, "opens_threads", tightens, widens},
		{"request of other agents", func(next *Structure) {
			opening(next).OnRequestOf = append(opening(next).OnRequestOf, SeatThreadForOwnerAgents)
		}, StructureObjectSeat, "opens_threads", widens, widens},
		{"never opens", func(next *Structure) { seatAt(next, 0).OpensThreads = &SeatThreadOpening{Total: &PlanCount{}} }, StructureObjectSeat, "opens_threads", tightens, widens},
		{"questions the owner", func(next *Structure) { seatAt(next, 0).QuestionsOwner = false }, StructureObjectSeat, "questions_owner", tightens, widens},
		{"delay", func(next *Structure) { seatAt(next, 0).AnswerWithin /= 2 }, StructureObjectSeat, "answer_within", widens, widens},
		{"end of sessions", func(next *Structure) { seatAt(next, 0).SessionsEnd = SeatSessionEndsWhenDelivered }, StructureObjectSeat, "sessions_end", widens, widens},
		{"goal", func(next *Structure) { daily(next).Goal = "Other." }, StructureObjectThread, "goal", widens, widens},
		{"no longer enters", func(next *Structure) { invoice(next).Participants = invoice(next).Participants[:2] }, StructureObjectTemplate, "participants", tightens, widens},
		{"no longer present", func(next *Structure) { daily(next).Participants = daily(next).Participants[:1] }, StructureObjectThread, "participants", widens, widens},
		{"no longer present but may enter", func(next *Structure) { daily(next).Participants[1].Entry = PlanParticipantMayEnter }, StructureObjectThread, "participants", widens, widens},
		{"woken", func(next *Structure) { daily(next).Participants[0].WokenByAll = true }, StructureObjectThread, "woken_by_all", widens, widens},
		{"wake-up", func(next *Structure) { daily(next).Wakeups[0].At = "10:00" }, StructureObjectThread, "wakeups", widens, widens},
		{"document", func(next *Structure) { daily(next).Documents = nil }, StructureObjectThread, "documents", widens, widens},
		{"answer required", func(next *Structure) { invoice(next).End = PlanThreadEnd{Kind: PlanThreadEndsFreely} }, StructureObjectTemplate, "end", widens, tightens},
		{"another answer also counts", func(next *Structure) { invoice(next).End.Owner = true }, StructureObjectTemplate, "end", widens, widens},
	} {
		t.Run(tc.name, func(t *testing.T) {
			covered[tc.field] = true
			before, after := changedSupport(t, tc.change)
			for _, way := range []struct {
				from, to Structure
				effect   StructureEffect
			}{{before, after, tc.effect}, {after, before, tc.back}} {
				comparison := compareWithoutDocuments(way.from, way.to)
				if len(comparison.Changes) != 1 || comparison.Effect != way.effect {
					t.Fatalf("got %+v, want one change that %s", comparison, way.effect)
				}
				change := comparison.Changes[0]
				if change.Object != tc.object || change.Field != tc.field || change.Kind != StructureChangeEdited {
					t.Errorf("got %+v, want %s of a %s", change, tc.field, tc.object)
				}
				if needsOwner := comparison.Approver == PlanPartyOwner; needsOwner != (way.effect == widens) {
					t.Errorf("approver = %q when it %s", comparison.Approver, way.effect)
				}
			}
		})
	}
	for _, constraint := range AllSeatConstraints() {
		if !covered[string(constraint)] {
			t.Errorf("no case changes the constraint %s of a seat", constraint)
		}
	}
	for _, constraint := range AllPlanThreadConstraints() {
		if !covered[string(constraint)] {
			t.Errorf("no case changes the constraint %s of a thread", constraint)
		}
	}
}

func TestCompareStructuresIgnoresPositionsAndOrder(t *testing.T) {
	before, after := changedSupport(t, func(next *Structure) {
		next.Layout = &StructureLayout{Seats: map[SeatKey]SheetPosition{"desk": {X: 4, Y: 2}}}
		slices.Reverse(next.Plan.Seats)
		slices.Reverse(next.Plan.Threads)
		slices.Reverse(next.Plan.Templates[0].Participants)
	})
	comparison := compareWithoutDocuments(before, after)
	if comparison.Effect != StructureEffectNone || comparison.Approver != "" || len(comparison.Changes)+len(comparison.Ready) != 0 {
		t.Errorf("got %+v, want no change", comparison)
	}
}

func TestAVersionThatTightensAndWidensNeedsAnApproval(t *testing.T) {
	before, after := changedSupport(t, func(next *Structure) {
		seatAt(next, 0).QuestionsOwner = false
		seatAt(next, 1).HeldBy.AtMost = 3
		next.Plan.Seats[1].OpensThreads.OnRequestOf = nil
	})
	comparison := compareWithoutDocuments(before, after)
	if comparison.Effect != StructureEffectWidens || comparison.Approver != PlanPartyOwner || len(comparison.Changes) != 3 {
		t.Errorf("got %+v, want the approval of the owner", comparison)
	}
}

func TestOnlyARemovalWaitsForSeatsToBeReady(t *testing.T) {
	legal := func(next *Structure) {
		next.Plan.Seats = append(next.Plan.Seats, planSeat("legal", "desk", 2), planSeat("audit", "desk", 1))
		next.Plan.Threads = append(next.Plan.Threads,
			standingThread("law", presentSeat("desk"), presentSeat("legal")), standingThread("audit", presentSeat("desk"), presentSeat("audit")))
	}
	every, one := StructureReadyEverySession, StructureReadyOneSession
	for _, tc := range []struct {
		name   string
		change func(*Structure)
		ready  []StructureReadySeat
	}{
		{"an added seat", func(next *Structure) { next.Plan.Seats = append(next.Plan.Seats, planSeat("new", "desk", 1)) }, nil},
		{"a lowered limit", func(next *Structure) { seatAt(next, 1).HeldBy.AtMost = 1 }, nil},
		{"a removed seat", func(next *Structure) {
			next.Plan.Seats = slices.Delete(next.Plan.Seats, 2, 3)
			next.Plan.Threads = slices.Delete(next.Plan.Threads, 2, 3)
		}, []StructureReadySeat{{"desk", one}, {"legal", every}}},
		{"a removed thread", func(next *Structure) { next.Plan.Threads = next.Plan.Threads[:3] }, []StructureReadySeat{{"desk", one}, {"audit", one}}},
		{"a removed participant", func(next *Structure) {
			next.Plan.Threads[2].Participants = next.Plan.Threads[2].Participants[:1]
		}, []StructureReadySeat{{"desk", one}, {"legal", one}}},
		{"a removed template", func(next *Structure) { next.Plan.Templates = nil }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := supportStructure(), supportStructure()
			legal(&before)
			legal(&after)
			tc.change(&after)
			if ready := compareWithoutDocuments(before, after).Ready; !slices.Equal(ready, tc.ready) {
				t.Errorf("ready = %v, want %v", ready, tc.ready)
			}
		})
	}
}

func changeEachField(t *testing.T, name string, count int, change func(next *Structure, index int) (field string, value reflect.Value)) {
	t.Helper()
	for index := range count {
		_, after := changedSupport(t, func(*Structure) {})
		field, value := change(&after, index)
		switch value.Kind() {
		case reflect.String:
			value.SetString("other")
		case reflect.Bool:
			value.SetBool(!value.Bool())
		case reflect.Int, reflect.Int64:
			value.SetInt(value.Int() + 1)
		case reflect.Pointer:
			value.Set(reflect.New(value.Type().Elem()))
		case reflect.Slice, reflect.Struct:
			if value.IsZero() {
				t.Fatalf("%s.%s has no value to remove in the plan of the test", name, field)
			}
			value.SetZero()
		default:
			t.Fatalf("%s.%s is of a kind this test does not change", name, field)
		}
		if comparison := compareWithoutDocuments(supportStructure(), after); comparison.Effect == StructureEffectNone {
			t.Errorf("a change of %s.%s is not seen", name, field)
		}
	}
}

func TestEveryFieldOfAPlanIsCompared(t *testing.T) {
	fields := func(of func(next *Structure) reflect.Value) func(*Structure, int) (string, reflect.Value) {
		return func(next *Structure, index int) (string, reflect.Value) {
			value := of(next)
			return value.Type().Field(index).Name, value.Field(index)
		}
	}
	for _, part := range []struct {
		name string
		of   func(next *Structure) reflect.Value
	}{
		{"plan", func(next *Structure) reflect.Value { return reflect.ValueOf(&next.Plan).Elem() }},
		{"seat", func(next *Structure) reflect.Value { return reflect.ValueOf(&next.Plan.Seats[1]).Elem() }},
		{"levels", func(next *Structure) reflect.Value { return reflect.ValueOf(&next.Plan.Seats[1].Levels).Elem() }},
		{"opening", func(next *Structure) reflect.Value { return reflect.ValueOf(next.Plan.Seats[1].OpensThreads).Elem() }},
		{"listed template", func(next *Structure) reflect.Value {
			return reflect.ValueOf(&next.Plan.Seats[1].OpensThreads.Templates[0]).Elem()
		}},
		{"thread", func(next *Structure) reflect.Value { return reflect.ValueOf(&next.Plan.Threads[1]).Elem() }},
		{"participant", func(next *Structure) reflect.Value {
			return reflect.ValueOf(&next.Plan.Threads[1].Participants[0]).Elem()
		}},
		{"end", func(next *Structure) reflect.Value { return reflect.ValueOf(&next.Plan.Templates[0].End).Elem() }},
	} {
		probe := supportStructure()
		changeEachField(t, part.name, part.of(&probe).NumField(), fields(part.of))
	}
}

func TestAnUnknownChangeWidens(t *testing.T) {
	before := &SeatThreadOpening{Total: &PlanCount{AtMost: 3}, OnRequestOf: []SeatThreadRequester{"friends"}}
	after := &SeatThreadOpening{Total: &PlanCount{AtMost: 2}}
	if effect := compareThreadOpening(before, after); effect != StructureEffectWidens {
		t.Errorf("an unknown requester removed with a lower number %s, want it to widen", effect)
	}
}

func compareWithoutDocuments(before, after Structure) StructureComparison {
	return CompareStructures(StructureSnapshot{Structure: before}, StructureSnapshot{Structure: after})
}

func TestChangingADefaultDocumentNeedsAnApproval(t *testing.T) {
	type documents = map[PlanDocumentKey]int64
	for _, tc := range []struct {
		name          string
		before, after documents
		changes       []StructureChange
	}{
		{"none", nil, documents{}, nil},
		{"the same", documents{"price-list": 4}, documents{"price-list": 4}, nil},
		{"another one", documents{"price-list": 4}, documents{"price-list": 5},
			[]StructureChange{{StructureChangeEdited, StructureObjectDocument, "price-list", "default", StructureEffectWidens}}},
		{"one added and one removed", documents{"rules": 1}, documents{"price-list": 4}, []StructureChange{
			{StructureChangeAdded, StructureObjectDocument, "price-list", "", StructureEffectWidens},
			{StructureChangeRemoved, StructureObjectDocument, "rules", "", StructureEffectWidens},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			comparison := CompareStructures(StructureSnapshot{supportStructure(), tc.before}, StructureSnapshot{supportStructure(), tc.after})
			if !slices.Equal(comparison.Changes, tc.changes) {
				t.Errorf("changes = %+v, want %+v", comparison.Changes, tc.changes)
			}
			if needsOwner := comparison.Approver == PlanPartyOwner; needsOwner != (len(tc.changes) > 0) {
				t.Errorf("approver = %q for %d changes", comparison.Approver, len(tc.changes))
			}
			if len(comparison.Ready) != 0 {
				t.Errorf("ready = %v, want nobody to wait for", comparison.Ready)
			}
		})
	}
}
