package structures

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const orders int64 = 2

func linkBench(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	service, store := installedCrew(t)
	store.seated = map[domain.SeatKey][]int64{"desk": {51}, "billing": {52}}
	owned := func(id, owner int64) domain.ThreadToLink {
		return domain.ThreadToLink{Thread: domain.Thread{
			ID: id, Subject: "Orders", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner,
		}}
	}
	store.links.threads = map[int64]domain.ThreadToLink{orders: owned(orders, alice.UserID), 20: owned(20, bob.UserID)}
	store.links.people = []domain.ThreadLinkPerson{{ParticipantID: 11, Handle: "Visitor", Actor: domain.GestureActor{Asked: domain.RecordedActor{Agent: 9}, IsGuest: true}}}
	return service, store
}

func approvalOf(card domain.ThreadLinkCard) domain.ThreadLinkApproval {
	approval := domain.ThreadLinkApproval{ThreadID: card.ThreadID, StructureID: card.StructureID, Version: card.Version, Readers: card.PastReaders(), LostInvitations: card.LostInvitations}
	for _, participant := range card.Participants {
		approval.Participants = append(approval.Participants, participant.ID)
	}
	return approval
}

func TestTheOwnerLinksAThreadOnceTheListIsApproved(t *testing.T) {
	for _, isWritten := range []bool{false, true} {
		service, store := linkBench(t)
		if isWritten {
			store.links.written = []int64{1}
		}
		card, err := service.ReadThreadLinkCard(context.Background(), alice, 1, "daily", orders)
		if err != nil || len(card.Readers) != 2 || card.Replaced == nil || card.Replaced.ID != 1 || card.Replaced.Closes == isWritten {
			t.Fatalf("card = %+v, %v", card, err)
		}
		if len(store.opened) != 1 || len(store.links.locked) != 0 {
			t.Fatalf("reading the card wrote something: %+v", store.opened)
		}
		store.signals = nil
		if _, err := service.LinkThread(context.Background(), alice, 1, "daily", approvalOf(card)); err != nil {
			t.Fatalf("link: %v", err)
		}
		former, linked := store.opened[0], store.opened[1]
		if former.origin.IsKept || former.isClosed == isWritten {
			t.Errorf("the replaced thread = %+v", former)
		}
		if !slices.Equal(linked.entered, []int64{51, 52}) || !linked.withOwner || !linked.reserved || len(linked.pins) != 1 || len(linked.approved) != 2 {
			t.Errorf("the linked thread = %+v", linked)
		}
		signals := []string{"user_1 structures.changed"}
		if !isWritten {
			signals = []string{"user_1 thread_state_changed", "thread_1 thread_state_changed", "user_1 structures.changed"}
		}
		if len(store.opened) != 2 || len(store.settled) == 0 || !slices.Equal(store.signals, signals) || !slices.Equal(store.links.locked, []int64{orders, 1}) {
			t.Errorf("%d threads, settled %v, signals %v, locked %v", len(store.opened), store.settled, store.signals, store.links.locked)
		}
		_, err = service.LinkThread(context.Background(), alice, 1, "daily", approvalOf(card))
		wantRefusal(t, "a second time", err, apiv3.CodeAlreadyTaken)
	}
}

func TestACrewThatBlocksAlsoTakesAThread(t *testing.T) {
	service, store := linkBench(t)
	store.crews[0].Mode = domain.CrewBlocks
	card, err := service.ReadThreadLinkCard(context.Background(), alice, 1, "daily", orders)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if _, err := service.LinkThread(context.Background(), alice, 1, "daily", approvalOf(card)); err != nil || len(store.opened) != 2 {
		t.Errorf("link: %v, %d threads", err, len(store.opened))
	}
}

func TestLinkingAThreadIsRefusedAndWritesNothing(t *testing.T) {
	session := domain.Actor{Kind: domain.ActorSession, UserID: alice.UserID, SessionID: 51}
	for name, tc := range map[string]struct {
		actor  domain.Actor
		crewID int64
		key    domain.PlanThreadKey
		thread int64
		code   apiv3.RefusalCode
	}{
		"a session of the owner":    {session, 1, "daily", orders, apiv3.CodeAccessDenied},
		"a guest":                   {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, 1, "daily", orders, apiv3.CodeAccessDenied},
		"a thread out of the plan":  {alice, 1, "gone", orders, apiv3.CodeNotFound},
		"a thread of someone else":  {alice, 1, "daily", 20, apiv3.CodeNotFound},
		"a thread that is not here": {alice, 1, "daily", 21, apiv3.CodeNotFound},
		"an unapproved list":        {alice, 1, "daily", orders, apiv3.CodeConfirmationRequired},
	} {
		service, store := linkBench(t)
		_, err := service.LinkThread(context.Background(), tc.actor, tc.crewID, tc.key, domain.ThreadLinkApproval{ThreadID: tc.thread})
		wantRefusal(t, name, err, tc.code)
		if len(store.opened) != 1 || !store.opened[0].origin.IsKept {
			t.Errorf("%s: something was written", name)
		}
		if tc.code == apiv3.CodeConfirmationRequired {
			continue
		}
		_, err = service.ReadThreadLinkCard(context.Background(), tc.actor, tc.crewID, tc.key, tc.thread)
		wantRefusal(t, name+" reading the card", err, tc.code)
	}
}

func TestTheCrewOfSomeoneElseIsAsIfItDidNotExist(t *testing.T) {
	service, _ := linkBench(t)
	for _, crewID := range []int64{1, 99} {
		_, read := service.ReadThreadLinkCard(context.Background(), bob, crewID, "daily", 20)
		_, linked := service.LinkThread(context.Background(), bob, crewID, "daily", domain.ThreadLinkApproval{ThreadID: 20})
		for _, err := range []error{read, linked} {
			if err == nil || err.Error() != domain.ErrNotFound.Error() {
				t.Errorf("crew %d: %v, want %v", crewID, err, domain.ErrNotFound)
			}
		}
	}
}

func TestAnApprovalEndsWhenTheCrewFollowsAnotherStructure(t *testing.T) {
	service, store := linkBench(t)
	card, err := service.ReadThreadLinkCard(context.Background(), alice, 1, "daily", orders)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if _, err := service.LinkThread(context.Background(), alice, 1, "daily", approvalOf(card)); err != nil {
		t.Fatalf("link: %v", err)
	}
	other := created(t, service, alice, twoSeatDraft("Greet again."))
	if _, err := service.Replace(context.Background(), alice, 1, other, 1, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if linked := store.opened[1]; !linked.origin.IsKept || len(linked.approved) != 0 {
		t.Errorf("under another structure: %+v", linked)
	}
}

func TestASeatAddedByAVersionIsNotApproved(t *testing.T) {
	service, store := linkBench(t)
	desk, billing := domain.ThreadReader{Party: domain.PlanPartySeat, Seat: "desk"}, domain.ThreadReader{Party: domain.PlanPartySeat, Seat: "billing"}
	follow := func(number int, draft Draft) {
		t.Helper()
		if _, err := service.Save(context.Background(), alice, 1, number-1, draft, true); err != nil {
			t.Fatalf("save version %d: %v", number, err)
		}
		if _, err := service.Validate(context.Background(), alice, 1, number, number-1, Decision{IsAppliedNow: true}); err != nil {
			t.Fatalf("validate version %d: %v", number, err)
		}
	}
	if _, err := service.Validate(context.Background(), alice, 1, 1, 0, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("validate version 1: %v", err)
	}
	card, err := service.ReadThreadLinkCard(context.Background(), alice, 1, "daily", orders)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if _, err := service.LinkThread(context.Background(), alice, 1, "daily", approvalOf(card)); err != nil {
		t.Fatalf("link: %v", err)
	}
	linked := store.opened[1]
	if !slices.Equal(linked.approved, []domain.ThreadReader{desk, billing}) {
		t.Errorf("approved = %+v", linked.approved)
	}
	shorter := twoSeatDraft("Greet.")
	talk := shorter.Plan.Threads[0]
	talk.Key, talk.Name = "talk", "Between seats"
	shorter.Plan.Threads = append(shorter.Plan.Threads, talk)
	shorter.Plan.Threads[0].Participants = shorter.Plan.Threads[0].Participants[:2]
	follow(2, shorter)
	follow(3, twoSeatDraft("Greet again."))
	if store.crews[0].Version != 3 || !slices.Equal(linked.approved, []domain.ThreadReader{desk}) {
		t.Errorf("the crew follows version %d; a seat that left and came back is approved: %+v", store.crews[0].Version, linked.approved)
	}
}

func TestALinkedThreadThatThePlanDropsIsNamedThenStaysOpen(t *testing.T) {
	service, store := linkBench(t)
	ctx := context.Background()
	card, err := service.ReadThreadLinkCard(ctx, alice, 1, "daily", orders)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if _, err := service.LinkThread(ctx, alice, 1, "daily", approvalOf(card)); err != nil {
		t.Fatalf("link: %v", err)
	}
	draft := twoSeatDraft("")
	draft.Plan.Threads[0].Key = "evening"
	other := created(t, service, alice, draft)
	before, next := store.versions[store.crews[0].StructureID][0], store.versions[other][0]
	if changes := domain.CompareStructures(before.Snapshot(), next.Snapshot()).Changes; !slices.ContainsFunc(changes, func(change domain.StructureChange) bool {
		return change.Kind == domain.StructureChangeRemoved && change.Object == domain.StructureObjectThread && change.Key == string(store.opened[1].origin.Key)
	}) {
		t.Errorf("the change does not name the linked thread: %+v", changes)
	}
	if _, err := service.Replace(ctx, alice, 1, other, 1, Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if linked := store.opened[1]; linked.origin.IsKept || linked.isClosed {
		t.Errorf("the linked thread = %+v, want it out of the plan and open", linked)
	}
}

func TestLinkingThreadTransfersPlanWakeupsAndLeavesManualWakeupIntact(t *testing.T) {
	for _, tc := range []struct {
		name            string
		closes          bool
		wantManualState string
	}{
		{name: "replaced stays open", closes: false, wantManualState: string(domain.WakeupStateActive)},
		{name: "replaced closes", closes: true, wantManualState: string(domain.WakeupStateStopped)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, store := linkBench(t)
			ctx := context.Background()
			draft := twoSeatDraft("Greet.")
			draft.Plan.Threads[0].Wakeups = []domain.PlanWakeup{
				{Every: domain.PlanDuration(2 * time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Active {name} wake"},
				{Every: domain.PlanDuration(3 * time.Hour), Seats: []domain.SeatKey{"billing"}, Text: "Withdrawn {name} wake"},
			}
			if _, err := service.Save(ctx, alice, 1, 1, draft, false); err != nil {
				t.Fatalf("save with wakeups: %v", err)
			}
			if len(store.wakeups) != 2 {
				t.Fatalf("initial wakeups = %+v", store.wakeups)
			}
			keptFirst := testNow.Add(30 * time.Minute)
			keptNext := testNow.Add(90 * time.Minute)
			store.wakeups[0].FirstFireAt = keptFirst
			store.wakeups[0].NextFireAt = &keptNext
			store.wakeups[0].PausedAt, store.wakeups[0].PausedBySeat = &testNow, "desk"
			store.wakeups[1].State = string(domain.WakeupStateWithdrawn)
			store.wakeups[1].NextFireAt = nil

			manualNext := testNow.Add(45 * time.Minute)
			store.wakeups = append(store.wakeups, domain.Wakeup{
				ID: 99, ThreadID: 1, Body: "Manual reminder", FirstFireAt: manualNext, NextFireAt: &manualNext,
				State: string(domain.WakeupStateActive),
			})
			if !tc.closes {
				store.links.written = []int64{1}
			}

			card, err := service.ReadThreadLinkCard(ctx, alice, 1, "daily", orders)
			if err != nil || card.Replaced == nil || card.Replaced.Closes != tc.closes {
				t.Fatalf("card = %+v, %v", card, err)
			}
			if _, err := service.LinkThread(ctx, alice, 1, "daily", approvalOf(card)); err != nil {
				t.Fatalf("link: %v", err)
			}

			if store.wakeups[0].State != string(domain.WakeupStateStopped) {
				t.Errorf("replaced active plan wakeup state = %q, want stopped", store.wakeups[0].State)
			}
			if store.wakeups[2].State != tc.wantManualState {
				t.Errorf("manual wakeup on replaced thread state = %q, want %q", store.wakeups[2].State, tc.wantManualState)
			}

			var linkedWakeups []domain.Wakeup
			for _, wakeup := range store.wakeups {
				if wakeup.ThreadID == orders {
					linkedWakeups = append(linkedWakeups, wakeup)
				}
			}
			if len(linkedWakeups) != 2 {
				t.Fatalf("linked thread wakeups = %+v, want 2 transferred wakeups", linkedWakeups)
			}
			if linkedWakeups[0].Body != "Active Shop wake" || linkedWakeups[0].State != string(domain.WakeupStateActive) ||
				!linkedWakeups[0].FirstFireAt.Equal(keptFirst) || linkedWakeups[0].NextFireAt == nil || !linkedWakeups[0].NextFireAt.Equal(keptNext) {
				t.Errorf("transferred active wakeup = %+v, want preserved FirstFireAt %v and NextFireAt %v", linkedWakeups[0], keptFirst, keptNext)
			}
			if linkedWakeups[0].PausedAt == nil || !linkedWakeups[0].PausedAt.Equal(testNow) || linkedWakeups[0].PausedBySeat != "desk" {
				t.Errorf("transferred wakeup pause = %v by %q, want %v by desk", linkedWakeups[0].PausedAt, linkedWakeups[0].PausedBySeat, testNow)
			}
			if linkedWakeups[1].Body != "Withdrawn Shop wake" || linkedWakeups[1].State != string(domain.WakeupStateWithdrawn) ||
				linkedWakeups[1].NextFireAt != nil || linkedWakeups[1].FinishedAt == nil || linkedWakeups[1].EndReason != "withdrawn" {
				t.Errorf("transferred withdrawn wakeup = %+v, want withdrawn with nil NextFireAt and finished", linkedWakeups[1])
			}

			nextVersion := draft
			nextVersion.Plan.Seats = slices.Clone(draft.Plan.Seats)
			nextVersion.Plan.Seats[0].Brief = "Updated brief."
			if _, err := service.Save(ctx, alice, 1, 2, nextVersion, false); err != nil {
				t.Fatalf("save next version: %v", err)
			}
			linkedCount := 0
			for _, wakeup := range store.wakeups {
				if wakeup.ThreadID == orders {
					linkedCount++
				}
			}
			if linkedCount != 2 {
				t.Errorf("next version recreated withdrawn wakeup on linked thread: %d wakeups", linkedCount)
			}
		})
	}
}
