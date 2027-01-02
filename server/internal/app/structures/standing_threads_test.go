package structures

import (
	"context"
	"slices"
	"testing"
	"time"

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

	if _, err := service.Remove(ctx, alice, 1, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if daily.origin.IsKept || store.opened[1].origin.IsKept || daily.reserved {
		t.Error("a removed crew keeps its threads")
	}
	if !slices.Equal(store.settled, []int64{1, 1, 1}) {
		t.Errorf("who is woken was settled for crews %v, want once for each change", store.settled)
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
	store.caller.CrewID = 1
	if _, err := service.Remove(ctx, helper, 1, Decision{Reason: "The shop closed"}); err != nil {
		t.Fatalf("ask to remove: %v", err)
	}
	if cards, err := service.PendingRequests(ctx, alice.UserID); err != nil || len(cards) != 1 || cards[0].Crews[0].Documents["rules"] != 8 || cards[0].DocumentTitles[8] != "Rules of the shop" {
		t.Errorf("cards = %+v, %v", cards, err)
	}
	_, err = service.NameDocuments(ctx, alice, 1, map[domain.PlanDocumentKey]int64{"rules": 9})
	wantRefusal(t, "a document that the owner cannot read", err, apiv3.CodeInvalidField)
	_, err = service.NameDocuments(ctx, alice, 1, map[domain.PlanDocumentKey]int64{"other": 8})
	wantRefusal(t, "a key that the plan does not have", err, apiv3.CodeInvalidField)
	if _, err := service.NameDocuments(ctx, alice, 1, nil); err != nil || store.opened[0].pins[0].DocumentID != 7 || store.records[0].LastVersion != 1 {
		t.Errorf("back to the default document = %+v, %v", store.opened[0].pins, err)
	}
}

func TestWithdrawnPlanWakeupStaysWithdrawnUntilVersionChangesIt(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	store.titles[8] = "Other rules"
	draft := supportDraft()
	draft.Plan.Threads[0].Wakeups = []domain.PlanWakeup{
		{Every: domain.PlanDuration(2 * time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Check {name} queue"},
	}
	structure := created(t, service, alice, draft)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	if len(store.wakeups) != 1 || store.wakeups[0].State != string(domain.WakeupStateActive) || store.wakeups[0].Body != "Check Shop queue" {
		t.Fatalf("initial wakeups = %+v", store.wakeups)
	}
	store.wakeups[0].State = string(domain.WakeupStateWithdrawn)

	if _, err := service.NameDocuments(ctx, alice, 1, map[domain.PlanDocumentKey]int64{"rules": 8}); err != nil {
		t.Fatalf("NameDocuments: %v", err)
	}
	if len(store.wakeups) != 1 {
		t.Fatalf("NameDocuments recreated withdrawn wakeup: %+v", store.wakeups)
	}

	versionTwo := draft
	versionTwo.Plan.Seats = slices.Clone(draft.Plan.Seats)
	versionTwo.Plan.Seats[0].Brief = "Greet nicely."
	if _, err := service.Save(ctx, alice, structure, 1, versionTwo, false); err != nil {
		t.Fatalf("Save v2: %v", err)
	}
	if len(store.wakeups) != 1 {
		t.Fatalf("unchanged wakeup recreated in v2: %+v", store.wakeups)
	}

	versionThree := versionTwo
	versionThree.Plan.Threads = slices.Clone(versionTwo.Plan.Threads)
	versionThree.Plan.Threads[0].Wakeups = []domain.PlanWakeup{
		{Every: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Check queue"},
	}
	if _, err := service.Save(ctx, alice, structure, 2, versionThree, false); err != nil {
		t.Fatalf("Save v3: %v", err)
	}
	if len(store.wakeups) != 2 || store.wakeups[1].State != string(domain.WakeupStateActive) {
		t.Fatalf("changed wakeup not created in v3: %+v", store.wakeups)
	}
}

func TestClosedStandingThreadCreatesNoPlanWakeups(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	draft := supportDraft()
	structure := created(t, service, alice, draft)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.opened[0].isClosed = true

	next := draft
	next.Plan.Threads = slices.Clone(draft.Plan.Threads)
	next.Plan.Threads[0].Wakeups = []domain.PlanWakeup{
		{Every: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Ping"},
	}
	if _, err := service.Save(ctx, alice, structure, 1, next, false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if len(store.wakeups) != 0 {
		t.Fatalf("closed standing thread created wakeups: %+v", store.wakeups)
	}
}

func TestRemovingCrewStopsStandingAndTemplatePlanWakeups(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	draft := supportDraft()
	draft.Plan.Threads[0].Wakeups = []domain.PlanWakeup{
		{Every: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Standing ping"},
	}
	structure := created(t, service, alice, draft)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	templateOrigin := domain.CrewThreadOrigin{ThreadID: 99, CrewID: 1, StructureID: structure, Version: 1, Kind: domain.StructureObjectTemplate, Key: "incident"}
	if err := store.CreatePlanWakeups(ctx, templateOrigin, []domain.Wakeup{
		{ThreadID: 99, Body: "Template ping", TargetSeats: []domain.SeatKey{"desk"}},
	}); err != nil {
		t.Fatalf("create template wakeup: %v", err)
	}
	otherCrewOrigin := domain.CrewThreadOrigin{ThreadID: 100, CrewID: 2, StructureID: structure, Version: 1, Kind: domain.StructureObjectTemplate, Key: "incident"}
	if err := store.CreatePlanWakeups(ctx, otherCrewOrigin, []domain.Wakeup{
		{ThreadID: 100, Body: "Other crew ping", TargetSeats: []domain.SeatKey{"desk"}},
	}); err != nil {
		t.Fatalf("create other crew wakeup: %v", err)
	}

	if _, err := service.Remove(ctx, alice, 1, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if store.wakeups[0].State != string(domain.WakeupStateStopped) {
		t.Errorf("standing wakeup state = %q, want stopped", store.wakeups[0].State)
	}
	if store.wakeups[1].State != string(domain.WakeupStateStopped) {
		t.Errorf("template wakeup state = %q, want stopped", store.wakeups[1].State)
	}
	if store.wakeups[2].State != string(domain.WakeupStateActive) {
		t.Errorf("other crew wakeup state = %q, want active", store.wakeups[2].State)
	}
}
