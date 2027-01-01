package structures

import (
	"context"
	"slices"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestACrewOpensItsStandingThreadsOnceAndFollowsItsPlan(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	draft := supportDraft()
	draft.Plan.Threads[0].Name = "Day of {name}"
	structure := created(t, service, alice, draft)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	daily := store.opened[0]
	if len(store.opened) != 1 || daily.thread.Subject != "Day of Shop" || daily.thread.CreatedBy != 0 || daily.thread.Access != domain.ThreadAccessInvitation ||
		!daily.withOwner || !daily.reserved || daily.origin.Version != 1 || daily.origin.Key != "daily" {
		t.Fatalf("opened = %+v", daily)
	}
	if len(daily.pins) != 1 || daily.pins[0].DocumentID != 7 || daily.pins[0].Version != 1 {
		t.Errorf("pinned = %+v", daily.pins)
	}

	store.seated = map[domain.SeatKey][]int64{"desk": {51}}
	next := supportDraft()
	alerts := next.Plan.Threads[0]
	alerts.Key, alerts.Documents, alerts.Participants = "alerts", nil, slices.Clone(alerts.Participants[1:])
	next.Plan.Threads = append(next.Plan.Threads, alerts)
	if _, err := service.Save(ctx, alice, structure, 1, next, false); err != nil {
		t.Fatalf("save: %v", err)
	}
	if len(store.opened) != 2 || !daily.origin.IsKept || daily.origin.Version != 1 || !slices.Equal(store.opened[1].entered, []int64{51}) ||
		store.opened[1].reserved || store.opened[1].withOwner || store.opened[1].origin.Version != 2 {
		t.Errorf("after a new thread = %+v, %+v", daily, store.opened[1])
	}

	if _, err := service.Remove(ctx, alice, 1, Decision{IsConfirmed: true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if daily.origin.IsKept || store.opened[1].origin.IsKept || daily.reserved {
		t.Error("a removed crew keeps its threads")
	}
}

func TestANewVersionChangesWhatWakesASeatAlreadyThere(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.seated = map[domain.SeatKey][]int64{"desk": {51}}
	for version, wokenByAll := range []bool{false, true} {
		next := supportDraft()
		next.Plan.Threads[0].Participants = slices.Clone(next.Plan.Threads[0].Participants)
		next.Plan.Threads[0].Participants[1].WokenByAll = wokenByAll
		next.Plan.Seats[0].Brief = []string{"Greet.", "Greet again."}[version]
		if _, err := service.Save(ctx, alice, structure, version+1, next, false); err != nil {
			t.Fatalf("save: %v", err)
		}
		daily := store.opened[0]
		if !slices.Equal(daily.wakes.Sessions, []int64{51}) || (len(daily.wakes.Quiet) == 0) != wokenByAll || len(daily.entered) != 0 {
			t.Errorf("woken by all = %v: %+v, entered %v", wokenByAll, daily.wakes, daily.entered)
		}
	}
}

func TestACrewNamesAnotherDocument(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	store.titles[8] = "Rules of the shop"
	structure := created(t, service, alice, supportDraft())
	setup := CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, Documents: map[domain.PlanDocumentKey]int64{"rules": 8}}
	_, err := service.Install(ctx, helper, setup)
	wantRefusal(t, "an agent names a document", err, apiv3.CodeNotOwner)
	store.opened, store.named = nil, map[int64]map[domain.PlanDocumentKey]int64{}
	if _, err := service.Install(ctx, alice, setup); err != nil || store.opened[0].pins[0].DocumentID != 8 {
		t.Fatalf("install with another document: %v", err)
	}
	if shown, err := service.Read(ctx, alice, structure); err != nil || shown.Crews[0].Documents["rules"] != 8 || shown.DocumentTitles[8] != "Rules of the shop" {
		t.Errorf("shown = %+v, %v", shown.Crews, err)
	}
	_, err = service.NameDocuments(ctx, alice, 1, map[domain.PlanDocumentKey]int64{"rules": 9})
	wantRefusal(t, "a document that the owner cannot read", err, apiv3.CodeInvalidField)
	_, err = service.NameDocuments(ctx, alice, 1, map[domain.PlanDocumentKey]int64{"other": 8})
	wantRefusal(t, "a key that the plan does not have", err, apiv3.CodeInvalidField)
	if _, err := service.NameDocuments(ctx, alice, 1, nil); err != nil || store.opened[0].pins[0].DocumentID != 7 || store.records[0].LastVersion != 1 {
		t.Errorf("back to the default document = %+v, %v", store.opened[0].pins, err)
	}
}
