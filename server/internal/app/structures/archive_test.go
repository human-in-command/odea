package structures

import (
	"context"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAStructureIsArchivedAndRestoredWithNothingLost(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())

	_, err := service.Archive(ctx, helper, structure, "Unused")
	wantRefusal(t, "an agent on its own draft", err, apiv3.CodeNotOwner)
	if _, err = service.Archive(ctx, alice, structure, strings.Repeat("a", domain.StructureReasonMax+1)); err == nil {
		t.Error("a reason that is too long is accepted")
	}
	_, err = service.Restore(ctx, alice, structure, "")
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

	shown, err := service.Archive(ctx, alice, structure, "Unused")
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
