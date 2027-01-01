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

func TestAStructureIsArchivedAndRestoredWithNothingLost(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())

	if _, err := service.Archive(ctx, alice, structure, strings.Repeat("a", domain.StructureReasonMax+1)); err == nil {
		t.Error("a reason that is too long is accepted")
	}
	_, err := service.Restore(ctx, alice, structure, "")
	wantRefusal(t, "restore a structure in use", err, apiv3.CodeAlreadyDone)

	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	_, err = service.Archive(ctx, alice, structure, "Unused")
	wantRefusal(t, "a followed structure", err, apiv3.CodeStructureFollowed)
	if !strings.Contains(err.Error(), `"Shop"`) {
		t.Errorf("the crew is not named: %v", err)
	}
	if _, err := service.Remove(ctx, alice, 1, Decision{}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	store.signals = nil
	shown, err := service.Archive(ctx, alice, structure, "Unused")
	if !slices.Equal(store.signals, []string{"user_1 structures.changed"}) {
		t.Errorf("signals = %v", store.signals)
	}
	if err != nil || shown.Record.ArchivedAt == nil || shown.Version.Number != 1 {
		t.Fatalf("archived = %+v, %v", shown.Record, err)
	}
	if listed, err := service.List(ctx, alice, false); err != nil || len(listed) != 0 {
		t.Errorf("listed = %+v, %v", listed, err)
	}
	if listed, err := service.List(ctx, alice, true); err != nil || len(listed) != 1 {
		t.Errorf("listed with the archived ones = %+v, %v", listed, err)
	}
	_, err = service.Archive(ctx, alice, structure, "Again")
	wantRefusal(t, "archived twice", err, apiv3.CodeAlreadyDone)
	_, err = service.Save(ctx, alice, structure, 1, twoSeatDraft("Sort"), false)
	wantRefusal(t, "a change", err, apiv3.CodeStructureArchived)
	err = service.SaveLayout(ctx, alice, structure, domain.StructureLayout{})
	wantRefusal(t, "a position", err, apiv3.CodeStructureArchived)
	_, err = service.Validate(ctx, alice, structure, 1, 0, Decision{})
	wantRefusal(t, "a validation", err, apiv3.CodeStructureArchived)
	_, err = service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves})
	wantRefusal(t, "an installation", err, apiv3.CodeStructureArchived)
	other := created(t, service, alice, supportDraft())
	installed, err := service.Install(ctx, alice, CrewSetup{StructureID: other, Version: 1, Name: "Bakery", Mode: domain.CrewObserves})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	_, err = service.Replace(ctx, alice, installed.Crews[0].ID, structure, 1, Decision{})
	wantRefusal(t, "a replacement by an archived structure", err, apiv3.CodeStructureArchived)
	if _, err := service.Duplicate(ctx, alice, structure, "Copy"); err != nil {
		t.Errorf("duplicate an archived structure: %v", err)
	}
	if _, err := service.Archive(ctx, alice, created(t, service, alice, supportDraft()), ""); err != nil {
		t.Errorf("archive without a reason: %v", err)
	}

	shown, err = service.Restore(ctx, alice, structure, "")
	if err != nil || shown.Record.ArchivedAt != nil || shown.Version.Number != 1 || len(store.versions[structure]) != 1 {
		t.Errorf("restored = %+v, %v", shown.Record, err)
	}
	if last := store.changes[len(store.changes)-1]; last.Gesture != domain.CrewChangeRestore || last.Version != 1 {
		t.Errorf("recorded = %+v", last)
	}
}

func TestArchivingClosesTheRequestsThatWaited(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	for _, crew := range []int64{1, 2} {
		if _, err := service.Remove(ctx, alice, crew, Decision{}); err != nil {
			t.Fatalf("remove: %v", err)
		}
	}
	if _, err := service.Archive(ctx, alice, 1, ""); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if cards, err := service.PendingRequests(ctx, alice.UserID); err != nil || len(cards) != 0 {
		t.Errorf("cards = %+v, %v", cards, err)
	}
	_, err := service.Accept(ctx, alice, 3, Decision{})
	wantRefusal(t, "accept on an archived structure", err, apiv3.CodeAlreadyResolved)
	if store.records[0].ArchivedAt == nil {
		t.Error("the structure is not archived")
	}
}

func TestAStructureIsNotArchivedWhileACrewWaitsToLeaveItOrToFollowIt(t *testing.T) {
	service, _ := benchWithAHeldCrew(t)
	ctx := context.Background()
	other := created(t, service, alice, withoutBilling())
	if shown, err := service.Replace(ctx, alice, 1, other, 1, Decision{}); err != nil || shown.Crews[0].Waiting == nil {
		t.Fatalf("replace = %+v, %v", shown.Crews, err)
	}
	for structure, want := range map[int64]string{1: "once their seats are ready", other: "followed, or about to be followed, by"} {
		_, err := service.Archive(ctx, alice, structure, "Unused")
		wantRefusal(t, want, err, apiv3.CodeStructureFollowed)
		if !strings.Contains(err.Error(), want) || strings.Count(err.Error(), `"Shop"`) != 1 {
			t.Errorf("structure %d: %v", structure, err)
		}
	}
}

func TestAnAgentOnlyAsksToArchiveAStructure(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, supportDraft())

	_, err := service.Archive(ctx, helper, structure, "")
	wantRefusal(t, "a request without a reason", err, apiv3.CodeInvalidField)
	asked, err := service.Archive(ctx, helper, structure, "Nobody follows it")
	if err != nil || asked.Request == nil || asked.Record.ArchivedAt != nil {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	cards, err := service.PendingRequests(ctx, alice.UserID)
	if err != nil || len(cards) != 1 || cards[0].After != nil || len(cards[0].Comparison.Changes) != 0 {
		t.Fatalf("cards = %+v, %v", cards, err)
	}
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	_, err = service.Accept(ctx, alice, asked.Request.ID, Decision{})
	wantRefusal(t, "a structure followed since", err, apiv3.CodeStructureFollowed)
	if _, err := service.Remove(ctx, alice, 1, Decision{}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := service.Accept(ctx, alice, asked.Request.ID, Decision{}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if store.records[structure-1].ArchivedAt == nil || !strings.Contains(store.told[helper.SessionID], "the structure is archived") {
		t.Errorf("accepted = %+v, told %q", store.records[structure-1], store.told[helper.SessionID])
	}
	_, err = service.Restore(ctx, helper, structure, "Needed again")
	wantRefusal(t, "a restoration by an agent", err, apiv3.CodeNotOwner)
	for actor, next := range map[domain.Actor]string{helper: "Ask the owner to restore it", alice: "Restore it to use it again."} {
		_, err = service.Archive(ctx, actor, structure, "Again")
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || !strings.HasPrefix(refusal.WhatToDo, next) {
			t.Errorf("archived twice by %s: %v", actor.Kind, err)
		}
	}
}

func TestAnArchiveRequestFallsWithANewVersion(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, supportDraft())
	asked, err := service.Archive(ctx, helper, structure, "Nobody follows it")
	if err != nil || asked.Request == nil {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	if _, err := service.Save(ctx, alice, structure, 1, twoSeatDraft("Sort"), false); err != nil {
		t.Fatalf("save: %v", err)
	}
	_, err = service.Accept(ctx, alice, asked.Request.ID, Decision{})
	wantRefusal(t, "a request on an older version", err, apiv3.CodeAlreadyResolved)
	if store.records[structure-1].ArchivedAt != nil || !strings.Contains(store.told[helper.SessionID], "nothing was applied") {
		t.Errorf("record = %+v, told %q", store.records[structure-1], store.told[helper.SessionID])
	}
}

func TestASecondAgentAndTheCrewsItDoesNotSee(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, supportDraft())
	if _, err := service.Archive(ctx, helper, structure, "Nobody follows it"); err != nil {
		t.Fatalf("ask: %v", err)
	}
	store.caller.Sessions = []int64{41}
	other := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 41}
	_, err := service.Archive(ctx, other, structure, "Unused")
	wantRefusal(t, "a second request", err, apiv3.CodeStructureRequestPending)

	for _, name := range []string{"Shop", "Bakery"} {
		if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: name, Mode: domain.CrewObserves}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	store.caller.CrewID = 2
	_, err = service.Archive(ctx, other, structure, "Unused")
	wantRefusal(t, "a followed structure", err, apiv3.CodeStructureFollowed)
	if said := err.Error(); !strings.Contains(said, `"Bakery"`) || strings.Contains(said, "Shop") || !strings.Contains(said, "crews you do not see (1)") {
		t.Errorf("told = %q", said)
	}
}
