package structures

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func twoSeatDraft(brief string) Draft {
	draft := supportDraft()
	billing := draft.Plan.Seats[0]
	billing.Key, billing.Name, billing.Above = "billing", "Billing", "desk"
	draft.Plan.Seats[0].Brief = brief
	draft.Plan.Seats = append(draft.Plan.Seats, billing)
	draft.Plan.Threads[0].Participants = append(draft.Plan.Threads[0].Participants,
		domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "billing", Entry: domain.PlanParticipantPresent, WokenByAll: true})
	return draft
}

func created(t *testing.T, service *Service, actor domain.Actor, draft Draft) int64 {
	t.Helper()
	view, err := service.Create(context.Background(), actor, draft, domain.StructureLayout{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return view.Record.ID
}

func TestAValidatedVersionReachesEveryCrew(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft("Greet."))
	for _, name := range []string{"Shop", "Bakery"} {
		if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: name, Mode: domain.CrewBlocks}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	if _, err := service.Validate(ctx, alice, structure, 1, 0, Decision{}); err != nil {
		t.Fatalf("validate version 1: %v", err)
	}
	next := supportDraft()
	next.Plan.Seats[0].Brief = "Greet for {name}."
	if saved, err := service.Save(ctx, alice, structure, 1, next, false); err != nil || saved.Crews[0].Version != 1 {
		t.Fatalf("a draft beside a validated version = %+v, %v", saved.Crews, err)
	}
	store.crews[0].Held = map[domain.SeatKey]int{"billing": 1}
	store.seated = map[domain.SeatKey][]int64{"desk": {51}, "billing": {52}}
	_, err := service.Validate(ctx, alice, structure, 2, 1, Decision{})
	wantRefusal(t, "a held seat goes", err, apiv3.CodeConfirmationRequired)

	shown, err := service.Validate(ctx, alice, structure, 2, 1, Decision{Reason: "Billing moved", IsConfirmed: true})
	if err != nil || len(shown.Crews) != 2 || shown.Crews[0].Version != 2 || shown.Crews[1].Version != 2 {
		t.Fatalf("validated = %+v, %v", shown.Crews, err)
	}
	if !slices.Equal(store.kept, []domain.SeatKey{"desk"}) || !strings.Contains(store.told[51], "Greet for Bakery.") || !strings.Contains(store.told[52], `no longer hold the seat "Billing"`) {
		t.Errorf("kept %v, told %v", store.kept, store.told)
	}
	last := store.changes[len(store.changes)-1]
	if last.Gesture != domain.CrewChangeValidate || last.Version != 2 || last.Reason != "Billing moved" || len(last.Crews) != 2 || last.Crews[0].FormerVersion != 1 {
		t.Errorf("recorded = %+v", last)
	}
}

func TestAnAgentSetsUpAndTightensItsOwnDraft(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, supportDraft())
	repository := int64(3)
	setup := CrewSetup{StructureID: structure, Version: 1, RepositoryID: &repository, Name: "Shop", Mode: domain.CrewObserves}
	if _, err := service.Install(ctx, helper, setup); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.crews[0].InstalledBy = &store.caller.Sessions[0]
	_, err := service.Install(ctx, helper, setup)
	wantRefusal(t, "a second crew on the repository, without a reason", err, apiv3.CodeInvalidField)

	wider := supportDraft()
	wider.Plan.Seats[0].HeldBy.AtMost, wider.Reason = 3, ""
	_, err = service.Save(ctx, helper, structure, 1, wider, true)
	wantRefusal(t, "an agent widens without a reason", err, apiv3.CodeInvalidField)
	unfinished := supportDraft()
	unfinished.Purpose = ""
	_, err = service.Save(ctx, alice, structure, 1, unfinished, false)
	wantRefusal(t, "an unfinished draft that a crew follows", err, apiv3.CodeInvalidField)
	if store.records[0].LastVersion != 1 || store.crews[0].Version != 1 {
		t.Fatal("a refused change was written")
	}

	tighter := supportDraft()
	tighter.Plan.Seats[0].Levels.Highest = domain.CognitiveLevelStandard
	saved, err := service.Save(ctx, helper, structure, 1, tighter, false)
	if err != nil || len(saved.Crews) != 1 || saved.Crews[0].Version != 2 {
		t.Errorf("tightened = %+v, %v", saved.Crews, err)
	}
	if last := store.changes[len(store.changes)-1]; last.Gesture != domain.CrewChangeEditDraft || *last.AuthorSessionID != helper.SessionID {
		t.Errorf("recorded = %+v", last)
	}
	if shown, err := service.Save(ctx, alice, structure, 2, wider, false); err != nil || shown.Crews[0].Version != 3 {
		t.Errorf("widened by the owner = %+v, %v", shown.Crews, err)
	}
}

func TestAnAgentNeverTakesSomethingFromAHeldSeat(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	open := twoSeatDraft("")
	open.Plan.Threads[0].Participants = append(open.Plan.Threads[0].Participants,
		domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter})
	structure := created(t, service, helper, open)
	if _, err := service.Install(ctx, helper, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.crews[0].InstalledBy = &store.caller.Sessions[0]
	store.crews[0].Held = map[domain.SeatKey]int{"billing": 1}
	asked, err := service.Save(ctx, helper, structure, 1, twoSeatDraft(""), true)
	if err != nil || asked.Request == nil || asked.Request.State != domain.StructureChangePending || asked.Crews[0].Version != 1 {
		t.Fatalf("an agent takes a participant from a held seat = %+v, %v", asked, err)
	}
	store.crews[0].Held = nil
	tighter := twoSeatDraft("")
	tighter.Plan.Seats[1].Levels.Highest = domain.CognitiveLevelStandard
	if saved, err := service.Save(ctx, helper, structure, 2, tighter, false); err != nil || saved.Request != nil || saved.Crews[0].Version != 3 {
		t.Errorf("with empty seats = %+v, %v", saved.Crews, err)
	}
	if store.changes[1].State != domain.StructureChangeOutdated {
		t.Errorf("the request that was overtaken = %+v", store.changes[1])
	}
}

func TestACrewIsReplacedSwitchedAndRemoved(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	night := twoSeatDraft("")
	night.Name, night.Plan.Seats[0].Name = "Night", "Night desk"
	first, second := created(t, service, alice, supportDraft()), created(t, service, alice, night)
	store.seated = map[domain.SeatKey][]int64{"desk": {51}}
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: first, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	_, err := service.Replace(ctx, alice, 1, first, 1, Decision{})
	wantRefusal(t, "the same structure", err, apiv3.CodeAlreadyDone)
	_, err = service.Replace(ctx, alice, 1, second, 2, Decision{})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a missing version: %v", err)
	}
	shown, err := service.Replace(ctx, alice, 1, second, 1, Decision{Reason: "Billing is needed"})
	if err != nil || shown.Record.ID != second || len(shown.Crews) != 1 {
		t.Fatalf("replaced = %+v, %v", shown, err)
	}
	if told := store.told[51]; told != "Your crew \"Shop\" now follows the structure \"Night\".\nYour seat \"Front desk\" is now called \"Night desk\".\n" {
		t.Errorf("told = %q", told)
	}
	if last := store.changes[len(store.changes)-1]; last.StructureID != second || last.Crews[0].FormerStructureID != first {
		t.Errorf("recorded = %+v", last)
	}

	if shown, err = service.SwitchMode(ctx, alice, 1, domain.CrewBlocks, "Ready"); err != nil || shown.Crews[0].Mode != domain.CrewBlocks {
		t.Errorf("switched = %+v, %v", shown.Crews, err)
	}
	_, err = service.SwitchMode(ctx, alice, 1, domain.CrewBlocks, "")
	wantRefusal(t, "the same mode", err, apiv3.CodeAlreadyDone)

	store.crews[0].Held = map[domain.SeatKey]int{"desk": 1}
	_, err = service.Remove(ctx, alice, 1, Decision{})
	wantRefusal(t, "a crew at work", err, apiv3.CodeConfirmationRequired)
	shown, err = service.Remove(ctx, alice, 1, Decision{IsConfirmed: true})
	if err != nil || shown.Record.ID != second || len(shown.Crews) != 0 || len(store.kept) != 0 || store.crews[0].RemovedAt == nil {
		t.Errorf("removed = %+v, %v", shown, err)
	}
	if _, err = service.SwitchMode(ctx, alice, 1, domain.CrewObserves, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a removed crew: %v", err)
	}
	var gestures []domain.CrewChangeGesture
	for _, change := range store.changes {
		gestures = append(gestures, change.Gesture)
	}
	if !slices.Equal(gestures, []domain.CrewChangeGesture{domain.CrewChangeInstall, domain.CrewChangeReplace, domain.CrewChangeSwitchMode, domain.CrewChangeRemove}) {
		t.Errorf("history = %v", gestures)
	}
}

func TestACrewThatAnAgentMayNotSeeIsOnlyCounted(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	for _, name := range []string{"Shop", "Bakery"} {
		if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: name, Mode: domain.CrewObserves}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	store.caller.CrewID = 2
	shown, err := service.Read(ctx, helper, structure)
	if err != nil || len(shown.Crews) != 1 || shown.Crews[0].Name != "Bakery" || shown.HiddenCrews != 1 {
		t.Errorf("seen by an agent = %+v, %d hidden, %v", shown.Crews, shown.HiddenCrews, err)
	}
	changes, err := service.Changes(ctx, helper, structure)
	if err != nil || len(changes) != 2 || changes[0].HiddenCrews != 1 || len(changes[0].Crews) != 0 || len(changes[1].Crews) != 1 {
		t.Errorf("changes seen by an agent = %+v, %v", changes, err)
	}
	if _, err := service.Remove(ctx, helper, 1, Decision{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a hidden crew: %v", err)
	}
	_, err = service.Remove(ctx, helper, 2, Decision{IsConfirmed: true})
	wantRefusal(t, "an agent removes its crew without a reason", err, apiv3.CodeInvalidField)
	for name, call := range map[string]func() error{
		"install": func() error {
			_, err := service.Install(ctx, bob, CrewSetup{StructureID: structure, Version: 1, Name: "Mine", Mode: domain.CrewObserves})
			return err
		},
		"remove":  func() error { _, err := service.Remove(ctx, bob, 1, Decision{}); return err },
		"changes": func() error { _, err := service.Changes(ctx, bob, structure); return err },
	} {
		if err := call(); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s by another user: %v, want not found", name, err)
		}
	}
}
