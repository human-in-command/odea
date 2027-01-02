package structures

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func benchWithAHeldCrew(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	service, store := newBench()
	ctx := context.Background()
	first := twoSeatDraft("")
	orders := first.Plan.Threads[0]
	orders.Key, orders.Name = "orders", "Orders"
	first.Plan.Threads = append(first.Plan.Threads, orders)
	structure := created(t, service, alice, first)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewBlocks}); err != nil {
		t.Fatalf("install: %v", err)
	}
	if _, err := service.Validate(ctx, alice, structure, 1, 0, Decision{}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store.seat(1, "desk", 51)
	store.seat(1, "billing", 52, 53)
	store.opened[0].entered = []int64{51, 52, 53}
	return service, store
}

func validated(t *testing.T, service *Service, base int, draft Draft) StructureView {
	t.Helper()
	ctx := context.Background()
	if _, err := service.Save(ctx, alice, 1, base, draft, false); err != nil {
		t.Fatalf("save: %v", err)
	}
	shown, err := service.Validate(ctx, alice, 1, base+1, base, Decision{})
	if err != nil {
		t.Fatalf("validate version %d: %v", base+1, err)
	}
	return shown
}

func withoutBilling() Draft {
	draft := supportDraft()
	draft.Plan.Threads[0].Name = "Today"
	return draft
}

func TestARemovedSeatIsReadyThenLeaves(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	shown := validated(t, service, 1, withoutBilling())
	if held := shown.Crews[0].Waiting; held == nil || len(held.Seats) != 2 || held.Seats[1].Expected != 2 || store.opened[1].isClosed || len(store.opened[0].rewritten) != 0 {
		t.Fatalf("waiting = %+v", held)
	}
	store.work = domain.SeatWork{
		Requests: []domain.SeatWorkRequest{{MessageID: 900, ThreadID: 1, Subject: "Day to day"}, {MessageID: unreadableRequest, ThreadID: 2, Subject: "Private"}},
		Threads:  []domain.SeatWorkThread{{ThreadID: 40, Subject: "Invoice"}},
	}
	waiting, _ := service.settler.agreements.(*agreementStore)
	toBilling := domain.CrewMember{Party: domain.PlanPartySeat, Seat: "billing"}
	waiting.agreements = []domain.CrewAgreement{{ID: 1, State: domain.CrewAgreementPending, NeededAgreement: domain.NeededAgreement{CrewID: 1, Approver: toBilling}}}
	first := store.actAs(1, "billing", 52)
	_, err := service.ReadyForAgent(ctx, first, 1, "", false)
	wantRefusal(t, "work is left", err, apiv3.CodeConfirmationRequired)
	if sheet, err := service.ReadyForAgent(ctx, first, 1, "", true); err != nil || sheet.Crews[0].Crew.Waiting.Seats[1].Ready != 1 || store.crews[0].Version != 1 {
		t.Fatalf("one of two sessions = %+v, %v", sheet.Crews, err)
	}
	_, err = service.ReadyForAgent(ctx, first, 1, "", true)
	wantRefusal(t, "the same session again", err, apiv3.CodeAlreadyDone)
	_, err = service.ReadyForAgent(ctx, store.actAs(1, "desk", 51), 1, "billing", true)
	wantRefusal(t, "the seat above, too early", err, apiv3.CodeAccessDenied)
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "desk", 51), 1, "", true); err != nil {
		t.Fatalf("the neighbour: %v", err)
	}
	if waiting.agreements[0].Approver != toBilling {
		t.Errorf("an agreement climbs before the seat leaves: %+v", waiting.agreements[0].Approver)
	}
	store.told = map[int64]string{}
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "billing", 53), 1, "", true); err != nil || store.crews[0].Version != 2 {
		t.Fatalf("the last session: %v, crew %+v", err, store.crews[0])
	}
	if climbed := waiting.agreements[0]; climbed.Approver.Seat != "desk" || climbed.State != domain.CrewAgreementPending {
		t.Errorf("the agreement of the removed seat waits for %+v, %s", climbed.Approver, climbed.State)
	}
	if !slices.Equal(store.passed[51], []int64{900}) || !strings.Contains(store.told[51], `#900 in thread #1 "Day to day"`) || !strings.Contains(store.told[51], "1 open thread (#40)") ||
		!strings.Contains(store.told[51], "1 other open request not passed") || strings.Contains(store.told[51], "Private") || !strings.Contains(store.told[53], "1 open request went to a seat above") {
		t.Errorf("passed %v, told %q", store.passed, store.told[51])
	}
	if !store.opened[1].isClosed || store.opened[1].origin.IsKept || !slices.Equal(store.opened[0].rewritten, []string{"Today"}) || store.opened[0].isClosed {
		t.Errorf("threads = %+v, %+v", store.opened[0], store.opened[1])
	}
	service.SetSessionStopper(store)
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 2 || !slices.Equal(store.stopped, []int64{52, 53}) {
		t.Errorf("stopped = %d, %v, %v", moved, store.stopped, err)
	}
}

func TestADraftThatACrewFollowsWaitsToo(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.seat(1, "billing", 52)
	shown, err := service.Save(ctx, alice, structure, 1, withoutBilling(), false)
	if err != nil || shown.Crews[0].Waiting == nil || shown.Crews[0].Waiting.Gesture != domain.CrewChangeEditDraft || store.crews[0].Version != 1 {
		t.Fatalf("edited draft = %+v, %v", shown.Crews, err)
	}
}

func TestASeatThatLeavesAThreadIsAskedOnce(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	apart := twoSeatDraft("")
	apart.Plan.Threads[0].Participants = apart.Plan.Threads[0].Participants[:2]
	orders := twoSeatDraft("").Plan.Threads[0]
	orders.Key, orders.Name = "orders", "Orders"
	apart.Plan.Threads = append(apart.Plan.Threads, orders)
	if held := validated(t, service, 1, apart).Crews[0].Waiting; held == nil || held.Seats[1].Expected != 1 || held.Seats[1].Sessions != domain.StructureReadyOneSession {
		t.Fatalf("waiting = %+v", held)
	}
	store.work.Requests = []domain.SeatWorkRequest{{MessageID: 901, ThreadID: 2, Subject: "Orders"}}
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "billing", 53), 1, "", false); err != nil {
		t.Fatalf("a request of a thread it stays in holds it: %v", err)
	}
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "desk", 51), 1, "", false); err != nil || store.crews[0].Version != 2 {
		t.Fatalf("the last seat: %v, %+v", err, store.crews[0])
	}
	if !slices.Equal(store.opened[0].left, []int64{52, 53}) || !slices.Equal(store.opened[0].entered, []int64{51}) || len(store.stopping) != 0 {
		t.Errorf("thread = %+v, stopping %v", store.opened[0], store.stopping)
	}
}

func TestASecondChangeReplacesTheOneThatWaits(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	validated(t, service, 1, withoutBilling())
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "desk", 51), 1, "", false); err != nil {
		t.Fatalf("ready: %v", err)
	}
	store.told = map[int64]string{}
	again := withoutBilling()
	again.Plan.Seats[0].Brief = "Greet."
	held := validated(t, service, 2, again).Crews[0].Waiting
	if held == nil || held.Version != 3 || held.Seats[0].Ready != 1 || held.Seats[1].Ready != 0 || len(store.told) != 0 {
		t.Fatalf("waiting = %+v, told %v", held, store.told)
	}
	if store.changes[2].Crews[0].State != domain.CrewChangeReplaced {
		t.Errorf("the first change = %+v", store.changes[2])
	}
	if _, err := service.SwitchMode(ctx, alice, 1, domain.CrewObserves, ""); err != nil || store.crews[0].Mode != domain.CrewObserves {
		t.Errorf("mode: %v", err)
	}
	if left, _ := store.GetWaitingChange(ctx, 1); left == nil || left.Version != 3 {
		t.Errorf("a mode dropped what waits: %+v", left)
	}
	_, err := service.Replace(ctx, alice, 1, 1, 3, Decision{})
	if left, _ := store.GetWaitingChange(ctx, 1); err != nil || left == nil || left.Gesture != domain.CrewChangeReplace {
		t.Errorf("the same target again: %+v, %v", left, err)
	}
	back := twoSeatDraft("")
	orders := back.Plan.Threads[0]
	orders.Key, orders.Name = "orders", "Orders"
	back.Plan.Threads = append(back.Plan.Threads, orders)
	if shown := validated(t, service, 3, back); shown.Crews[0].Waiting != nil || shown.Crews[0].Version != 4 || !strings.Contains(store.told[52], "no longer have to say") {
		t.Errorf("back to what the crew follows = %+v, told %q", shown.Crews[0], store.told[52])
	}
}

func TestARemovalThatWaitsIsCancelledByTheStructureTheCrewFollows(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	if shown, err := service.Remove(ctx, alice, 1, Decision{}); err != nil || shown.Crews[0].Waiting == nil {
		t.Fatalf("remove = %+v, %v", shown.Crews, err)
	}
	shown, err := service.Replace(ctx, alice, 1, 1, 1, Decision{})
	if err != nil || shown.Crews[0].Waiting != nil || store.crews[0].RemovedAt != nil || len(store.stopping) != 0 || len(store.seatPlaces[1]) != 3 {
		t.Errorf("cancelled = %+v, %v", shown.Crews, err)
	}
	_, err = service.Replace(ctx, alice, 1, 1, 1, Decision{})
	wantRefusal(t, "nothing waits", err, apiv3.CodeAlreadyDone)
}

func TestANewVersionOfWhatACrewLeavesKeepsItsDeparture(t *testing.T) {
	for _, gesture := range []domain.CrewChangeGesture{domain.CrewChangeRemove, domain.CrewChangeReplace} {
		service, store := benchWithAHeldCrew(t)
		ctx := context.Background()
		var err error
		if gesture == domain.CrewChangeRemove {
			_, err = service.Remove(ctx, alice, 1, Decision{})
		} else {
			night := supportDraft()
			night.Name = "Night"
			_, err = service.Replace(ctx, alice, 1, created(t, service, alice, night), 1, Decision{})
		}
		if err != nil {
			t.Fatalf("%s: %v", gesture, err)
		}
		shown := validated(t, service, 1, withoutBilling())
		if held := shown.Crews[0].Waiting; held == nil || held.Gesture != gesture || shown.Crews[0].Version != 1 {
			t.Errorf("%s, then a new version = %+v", gesture, shown.Crews[0])
		}
		if last := store.changes[len(store.changes)-1]; last.Gesture != domain.CrewChangeValidate || len(last.Crews) != 0 {
			t.Errorf("%s: the new version touched %+v", gesture, last.Crews)
		}
		back, err := service.Replace(ctx, alice, 1, 1, 2, Decision{IsAppliedNow: true})
		if err != nil || back.Crews[0].Waiting != nil || back.Crews[0].Version != 2 || store.crews[0].RemovedAt != nil {
			t.Errorf("%s, cancelled = %+v, %v", gesture, back.Crews, err)
		}
	}
}

func TestAnAgentNeverReplacesAloneWhatTheOwnerDecided(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, twoSeatDraft(""))
	if _, err := service.Install(ctx, helper, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.crews[0].InstalledBy = &store.caller.Sessions[0]
	store.seat(1, "billing", 52)
	if _, err := service.Save(ctx, alice, structure, 1, withoutBilling(), false); err != nil {
		t.Fatalf("the owner removes the seat: %v", err)
	}
	back := twoSeatDraft("")
	back.Reason = "Billing still has work"
	asked, err := service.Save(ctx, helper, structure, 2, back, false)
	if err != nil || asked.Request == nil || asked.Request.State != domain.StructureChangePending {
		t.Fatalf("the agent puts the seat back = %+v, %v", asked.Request, err)
	}
	if left, _ := store.GetWaitingChange(ctx, 1); left == nil || left.Version != 2 || store.crews[0].Version != 1 {
		t.Fatalf("what the owner decided = %+v", left)
	}
	if _, err := service.Accept(ctx, alice, asked.Request.ID, Decision{}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if left, _ := store.GetWaitingChange(ctx, 1); left != nil || store.crews[0].Version != 3 || store.changes[1].Crews[0].State != domain.CrewChangeReplaced || store.changes[1].Crews[0].SettledAt == nil {
		t.Errorf("once accepted: %+v, crew %+v, changes %+v", left, store.crews[0], store.changes)
	}
}

func TestAnAgentReplacesItsOwnWaitOnlyToTighten(t *testing.T) {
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
	store.seat(1, "billing", 52)
	tighter := twoSeatDraft("")
	tighter.Plan.Seats[0].Levels.Highest = domain.CognitiveLevelStandard
	for version, draft := range []Draft{twoSeatDraft(""), tighter} {
		if saved, err := service.Save(ctx, helper, structure, version+1, draft, false); err != nil || saved.Request != nil || saved.Crews[0].Waiting == nil || saved.Crews[0].Waiting.Version != version+2 {
			t.Fatalf("version %d = %+v, %v", version+2, saved.Crews, err)
		}
	}
	open.Reason = "Helpers are needed"
	if asked, err := service.Save(ctx, helper, structure, 3, open, false); err != nil || asked.Request == nil {
		t.Errorf("the agent gives back what it took = %+v, %v", asked.Request, err)
	}
	if left, _ := store.GetWaitingChange(ctx, 1); left == nil || left.Version != 3 {
		t.Errorf("waiting = %+v", left)
	}
}

func TestASessionIsToldOnlyOfTheThreadsItMayRead(t *testing.T) {
	for _, own := range []domain.SeatKey{"desk", "billing"} {
		service, store := benchWithAHeldCrew(t)
		ctx := context.Background()
		validated(t, service, 1, withoutBilling())
		store.work = domain.SeatWork{
			Requests: []domain.SeatWorkRequest{{MessageID: 900, ThreadID: 307, Subject: "Shared"}},
			Threads:  []domain.SeatWorkThread{{ThreadID: 308, Subject: "Private"}},
		}
		for index := range store.seatPlaces[1] {
			store.seatPlaces[1][index].IsAwake = false
		}
		store.seat(1, own, helper.SessionID)
		store.seatPlaces[1][len(store.seatPlaces[1])-1].IsAwake = own == "billing"
		store.actAs(1, own, helper.SessionID)
		_, err := service.ReadyForAgent(ctx, helper, 1, "billing", false)
		wantRefusal(t, "work is left", err, apiv3.CodeConfirmationRequired)
		if text := err.Error(); !strings.Contains(text, `"Shared"`) || strings.Contains(text, "Private") || !strings.Contains(text, "1 item in threads that you cannot read") {
			t.Errorf("from %s: refusal = %s", own, text)
		}
	}
}

func TestACrewThatWaitsForAStructureFollowsItsNextVersion(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	night := supportDraft()
	night.Name = "Night"
	structure := created(t, service, alice, night)
	shown, err := service.Replace(ctx, alice, 1, structure, 1, Decision{})
	if err != nil || shown.Record.ID != 1 || shown.Crews[0].Waiting == nil || shown.Crews[0].Waiting.StructureID != structure {
		t.Fatalf("replaced = %+v, %v", shown.Crews, err)
	}
	watched := supportDraft()
	watched.Name, watched.Plan.Seats[0].Brief = "Night", "Watch."
	if _, err := service.Save(ctx, alice, structure, 1, watched, false); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if left, _ := store.GetWaitingChange(ctx, 1); left == nil || left.StructureID != structure || left.Version != 2 || store.crews[0].StructureID != 1 {
		t.Errorf("waiting = %+v", left)
	}
}

func TestTheWorkerSeesTheSeatsThatComeAndGo(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	validated(t, service, 1, withoutBilling())
	store.seat(1, "billing", 54)
	store.told = map[int64]string{}
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 1 || store.told[54] == "" || len(store.told) != 1 {
		t.Fatalf("a session that arrived = %d, %v, told %v", moved, err, store.told)
	}
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 0 {
		t.Errorf("nothing new = %d, %v", moved, err)
	}
	store.seatPlaces[1] = nil
	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 1 || store.crews[0].Version != 2 {
		t.Errorf("everyone is gone = %d, %v, %+v", moved, err, store.crews[0])
	}
}

func TestOnlyTheOwnerAppliesWhatWaits(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	ctx := context.Background()
	_, err := service.ApplyWaiting(ctx, alice, 1)
	wantRefusal(t, "nothing waits", err, apiv3.CodeAlreadyDone)
	validated(t, service, 1, withoutBilling())
	_, err = service.ApplyWaiting(ctx, helper, 1)
	wantRefusal(t, "an agent", err, apiv3.CodeNotOwner)
	if _, err := service.ApplyWaiting(ctx, bob, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another user: %v, want not found", err)
	}
	_, err = service.ReadyForAgent(ctx, store.actAs(0, "", 51), 1, "", false)
	if !errors.Is(err, domain.ErrNotFound) && err == nil {
		t.Error("a session without a seat says that it is ready")
	}
	store.caller.CrewID = 1
	_, err = service.ReadyForAgent(ctx, helper, 1, "", false)
	wantRefusal(t, "without a seat", err, apiv3.CodeAccessDenied)
}

func TestARequestFromBeforeTheLinkSkipsWhoMayNotReadIt(t *testing.T) {
	chain := func(keys ...domain.SeatKey) domain.StructureSnapshot {
		var plan domain.StructurePlan
		above := domain.SeatKey("")
		for _, key := range keys {
			plan.Seats = append(plan.Seats, domain.Seat{Key: key, Name: string(key), Above: above})
			above = key
		}
		return domain.StructureSnapshot{Structure: domain.Structure{Plan: plan}}
	}
	move := domain.CrewMove{Crew: domain.CrewAtWork{Crew: domain.Crew{ID: 1, Name: "Shop"}}, Before: chain("lead", "night", "till"), After: chain("lead", "night")}
	before, after := domain.SeatWorkRequest{MessageID: 700, ThreadID: 1, Subject: "Orders", IsBeforeLink: true}, domain.SeatWorkRequest{MessageID: 800, ThreadID: 1, Subject: "Orders"}
	const lead, night, neighbour = 61, 62, 63
	for name, example := range map[string]struct {
		requests []domain.SeatWorkRequest
		readers  []int64
		want     map[int64][]int64
		told     map[int64]string
	}{
		"the seat above it may":        {[]domain.SeatWorkRequest{before, after}, []int64{lead}, map[int64][]int64{lead: {700}, night: {800}}, map[int64]string{lead: "#700 in", night: "#800 in"}},
		"a neighbour already reads it": {[]domain.SeatWorkRequest{before}, []int64{lead, neighbour}, map[int64][]int64{neighbour: {700}}, map[int64]string{neighbour: "#700 in"}},
		"nobody may":                   {[]domain.SeatWorkRequest{before, after}, nil, map[int64][]int64{night: {800}}, map[int64]string{night: "1 other open request not passed to you"}},
		"only requests since the link": {[]domain.SeatWorkRequest{after}, nil, map[int64][]int64{night: {800}}, map[int64]string{night: "#800 in"}},
	} {
		service, store := newBench()
		store.work = domain.SeatWork{Requests: example.requests}
		store.readers, store.told = map[int64][]int64{700: example.readers}, map[int64]string{}
		var loads []domain.SeatPlaceLoad
		for session, seat := range map[int64]domain.SeatKey{lead: "lead", night: "night", neighbour: "night"} {
			loads = append(loads, domain.SeatPlaceLoad{SeatPlace: domain.SeatPlace{HoldID: session, Seat: seat, SessionID: session}})
		}
		slices.SortFunc(loads, func(one, other domain.SeatPlaceLoad) int { return int(one.HoldID - other.HoldID) })
		passed, err := service.passWork(context.Background(), 1, move, "till", []int64{9}, loads)
		if err != nil || !reflect.DeepEqual(store.passed, example.want) {
			t.Errorf("%s: passed %v, %v, want %v", name, store.passed, err, example.want)
		}
		count := 0
		for _, load := range loads {
			count += load.OpenRequests
		}
		if count != passed || len(store.told) != len(example.told) {
			t.Errorf("%s: %d passed, %d counted, told %v", name, passed, count, store.told)
		}
		for session, line := range example.told {
			if !strings.Contains(store.told[session], line) || strings.Count(store.told[session], "\n") != 1 {
				t.Errorf("%s: session %d is told %q, want %q once", name, session, store.told[session], line)
			}
		}
		if line := store.told[lead]; strings.Contains(line, "not passed") || strings.Contains(line, "#800") {
			t.Errorf("%s: the lead hears of what went elsewhere: %q", name, line)
		}
	}
}
