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

func widerDraft(atMost int) Draft {
	draft := supportDraft()
	draft.Plan.Seats[0].HeldBy.AtMost, draft.Reason = atMost, "The desk was full four times"
	return draft
}

func benchWithARequest(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	service, store := newBench()
	structure := created(t, service, helper, supportDraft())
	for _, name := range []string{"Shop", "Bakery"} {
		if _, err := service.Install(context.Background(), alice, CrewSetup{StructureID: structure, Version: 1, Name: name, Mode: domain.CrewObserves}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	store.caller.CrewID = 1
	asked, err := service.Save(context.Background(), helper, structure, 1, widerDraft(3), false)
	if err != nil || asked.Request == nil || asked.Request.ID != 3 || asked.Request.HiddenCrews != 1 || asked.Version.Number != 2 {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	return service, store
}

func TestTheCardShowsWhatTheOwnerWouldAccept(t *testing.T) {
	service, store := benchWithARequest(t)
	store.crews[0].Held = map[domain.SeatKey]int{"desk": 1}
	cards, err := service.PendingRequests(context.Background(), alice.UserID)
	if err != nil || len(cards) != 1 {
		t.Fatalf("cards = %+v, %v", cards, err)
	}
	card := cards[0]
	if card.StructureName != "Support" || *card.Before != (VersionRef{StructureID: 1, Number: 1}) || *card.After != (VersionRef{StructureID: 1, Number: 2}) ||
		card.Comparison.Effect != domain.StructureEffectWidens || card.SessionsBefore.AtMost != 1 || card.SessionsAfter.AtMost != 3 ||
		len(card.Crews) != 2 || len(card.HeldSeats) != 0 || card.Request.Reason != "The desk was full four times" {
		t.Errorf("card = %+v", card)
	}
	if others, err := service.PendingRequests(context.Background(), bob.UserID); err != nil || len(others) != 0 {
		t.Errorf("another user reads %+v, %v", others, err)
	}
}

func TestTheCardOfEachGesture(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	open := supportDraft()
	open.Name = "Open"
	orders := open.Plan.Threads[0]
	orders.Key, orders.Name = "orders", "Orders"
	orders.Participants = []domain.PlanParticipant{open.Plan.Threads[0].Participants[1], {Party: domain.PlanPartyOutside, Entry: domain.PlanParticipantMayEnter}}
	open.Plan.Threads = append(open.Plan.Threads, orders)
	first, second := created(t, service, alice, twoSeatDraft("")), created(t, service, alice, open)
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: first, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.caller.CrewID = 1
	store.crews[0].Held = map[domain.SeatKey]int{"billing": 1}
	here, there := VersionRef{StructureID: first, Number: 1}, VersionRef{StructureID: second, Number: 1}
	for name, example := range map[string]struct {
		ask           func() (StructureView, error)
		before, after *VersionRef
		crews, held   int
		open          int
	}{
		"install": {func() (StructureView, error) {
			return service.Install(ctx, helper, CrewSetup{StructureID: second, Version: 1, Name: "Bakery", Mode: domain.CrewObserves, Reason: "A second shop"})
		}, nil, &there, 0, 0, 1},
		"replace": {func() (StructureView, error) {
			return service.Replace(ctx, helper, 1, second, 1, Decision{Reason: "Customers write to us"})
		}, &here, &there, 1, 1, 1},
		"remove": {func() (StructureView, error) {
			return service.Remove(ctx, helper, 1, Decision{Reason: "The shop closed"})
		}, &here, nil, 1, 1, 0},
	} {
		asked, err := example.ask()
		if err != nil || asked.Request == nil {
			t.Fatalf("%s: %+v, %v", name, asked.Request, err)
		}
		cards, err := service.PendingRequests(ctx, alice.UserID)
		if err != nil || len(cards) != 1 {
			t.Fatalf("%s: cards = %+v, %v", name, cards, err)
		}
		card := cards[0]
		if !sameVersion(card.Before, example.before) || !sameVersion(card.After, example.after) || len(card.Crews) != example.crews ||
			len(card.HeldSeats) != example.held || len(card.OpenThreads) != example.open {
			t.Errorf("%s: %+v", name, card)
		}
		if example.open > 0 && card.DocumentTitles[card.Documents["rules"]] != "House rules" {
			t.Errorf("%s: documents open to the outside = %v, %v", name, card.Documents, card.DocumentTitles)
		}
		if err := service.Close(ctx, alice, asked.Request.ID); err != nil {
			t.Errorf("%s: close: %v", name, err)
		}
	}
	if len(store.crews) != 1 || store.crews[0].StructureID != first || store.crews[0].RemovedAt != nil {
		t.Errorf("a closed request changed the crews: %+v", store.crews)
	}
}

func sameVersion(got, want *VersionRef) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}

func TestTheOwnerAcceptsARequest(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	if _, err := service.Accept(ctx, helper, 3, Decision{}); err == nil || store.changes[2].State != domain.StructureChangePending {
		t.Errorf("an agent accepts its own request: %v", err)
	}
	if _, err := service.Accept(ctx, bob, 3, Decision{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another user accepts: %v, want not found", err)
	}
	if _, err := service.Accept(ctx, alice, 3, Decision{Reason: "Until Friday"}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	settled := store.changes[2]
	if settled.State != domain.StructureChangeApplied || settled.Answer.Reason != "Until Friday" || len(settled.Crews) != 2 || *settled.AuthorSessionID != helper.SessionID ||
		len(store.changes) != 3 || store.crews[0].Version != 2 || store.crews[1].Version != 2 {
		t.Errorf("settled = %+v, crews %+v", settled, store.crews)
	}
	if told := store.told[helper.SessionID]; !strings.Contains(told, "accepted your request #3") || !strings.Contains(told, "Until Friday") {
		t.Errorf("told = %q", told)
	}
	wantRefusal(t, "a second answer", service.Refuse(ctx, alice, 3, ""), apiv3.CodeAlreadyResolved)
}

func TestOwnerStructureDecisionReasonAccepts4000RunesAndRejects4001WhileAgentStays500(t *testing.T) {
	ctx := context.Background()
	limitReason := strings.Repeat("é", domain.StructureAnswerReasonMax)
	tooLongReason := strings.Repeat("é", domain.StructureAnswerReasonMax+1)

	service, store := benchWithARequest(t)
	_, err := service.Accept(ctx, alice, 3, Decision{Reason: tooLongReason})
	wantRefusal(t, "accept >4000", err, apiv3.CodeInvalidField)
	if _, err := service.Accept(ctx, alice, 3, Decision{Reason: limitReason}); err != nil {
		t.Fatalf("accept 4000 runes: %v", err)
	}
	if store.changes[2].Answer == nil || store.changes[2].Answer.Reason != limitReason {
		t.Fatalf("stored accept reason len = %d", len(store.changes[2].Answer.Reason))
	}

	refuseService, refuseStore := benchWithARequest(t)
	wantRefusal(t, "refuse >4000", refuseService.Refuse(ctx, alice, 3, tooLongReason), apiv3.CodeInvalidField)
	if err := refuseService.Refuse(ctx, alice, 3, limitReason); err != nil {
		t.Fatalf("refuse 4000 runes: %v", err)
	}
	if refuseStore.changes[2].Answer == nil || refuseStore.changes[2].Answer.Reason != limitReason {
		t.Fatalf("stored refuse reason len = %d", len(refuseStore.changes[2].Answer.Reason))
	}

	_, err = refuseService.Validate(ctx, helper, 1, 1, 0, Decision{Reason: strings.Repeat("é", domain.StructureReasonMax+1)})
	wantRefusal(t, "agent validate >500", err, apiv3.CodeInvalidField)
}

func TestARefusedOrClosedRequestChangesNoCrew(t *testing.T) {
	for state, answer := range map[domain.StructureChangeState]func(*Service) error{
		domain.StructureChangeRefused: func(service *Service) error { return service.Refuse(context.Background(), alice, 3, "Too many") },
		domain.StructureChangeClosed:  func(service *Service) error { return service.Close(context.Background(), alice, 3) },
	} {
		t.Run(string(state), func(t *testing.T) {
			service, store := benchWithARequest(t)
			ctx := context.Background()
			if err := answer(service); err != nil {
				t.Fatalf("answer: %v", err)
			}
			if store.changes[2].State != state || store.crews[0].Version != 1 || store.crews[1].Version != 1 || store.told[helper.SessionID] == "" {
				t.Errorf("settled = %+v, crews %+v", store.changes[2], store.crews)
			}
			if kept, err := service.structures.GetStructure(ctx, alice.UserID, 1); err != nil || kept.FollowedVersion() != 1 {
				t.Errorf("followed = %+v, %v", kept, err)
			}
			store.caller.Sessions = []int64{41}
			other := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 41}
			if asked, err := service.Save(ctx, other, 1, 2, widerDraft(4), false); err != nil || asked.Request == nil {
				t.Errorf("another agent asks next = %+v, %v", asked.Request, err)
			}
		})
	}
}

func TestOneRequestWaitsForEachChange(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	again, err := service.Save(ctx, helper, 1, 2, widerDraft(4), false)
	if err != nil || again.Request == nil || store.changes[2].State != domain.StructureChangeOutdated || store.told[helper.SessionID] != "" {
		t.Fatalf("the same agent asks again = %+v, %v, told %q", again.Request, err, store.told[helper.SessionID])
	}
	store.caller.Sessions = []int64{41}
	other := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 41}
	_, err = service.Save(ctx, other, 1, 3, widerDraft(5), false)
	wantRefusal(t, "another agent asks", err, apiv3.CodeStructureRequestPending)
	if store.records[0].LastVersion != 3 {
		t.Errorf("the refused request left version %d", store.records[0].LastVersion)
	}
	store.changes[3].AuthorIsGone = true
	if asked, err := service.Save(ctx, other, 1, 3, widerDraft(5), false); err != nil || asked.Request == nil || store.changes[3].State != domain.StructureChangeOutdated {
		t.Errorf("after an author who is gone = %+v, %v", asked.Request, err)
	}
}

func TestAnOutdatedRequestIsNotApplied(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	if _, err := service.Save(ctx, alice, 1, 2, widerDraft(2), false); err != nil {
		t.Fatalf("the owner changes the draft: %v", err)
	}
	if store.changes[2].State != domain.StructureChangeOutdated || !strings.Contains(store.told[helper.SessionID], "nothing was applied") {
		t.Errorf("overtaken = %+v, told %q", store.changes[2], store.told[helper.SessionID])
	}
	store.changes[2].State = domain.StructureChangePending
	_, err := service.Accept(ctx, alice, 3, Decision{IsAppliedNow: true})
	wantRefusal(t, "accept an outdated request", err, apiv3.CodeStaleVersion)
	if store.changes[2].State != domain.StructureChangeOutdated || store.changes[2].Answer != nil || store.crews[0].Version != 3 {
		t.Errorf("settled = %+v, crews %+v", store.changes[2], store.crews)
	}
}

func TestAnAcceptedRequestWaitsForTheHeldSeats(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.caller.CrewID = 1
	asked, err := service.Remove(ctx, helper, 1, Decision{Reason: "The shop closed"})
	if err != nil || asked.Request == nil || store.crews[0].RemovedAt != nil {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	store.seat(1, "billing", 52)
	waiting, _ := service.settler.agreements.(*agreementStore)
	waiting.agreements = []domain.CrewAgreement{{ID: 1, State: domain.CrewAgreementPending, NeededAgreement: domain.NeededAgreement{CrewID: 1}}}
	shown, err := service.Accept(ctx, alice, asked.Request.ID, Decision{})
	if err != nil || len(shown.Crews) != 1 || shown.Crews[0].Waiting == nil || store.crews[0].RemovedAt != nil || store.changes[1].State != domain.StructureChangeApplied {
		t.Errorf("accepted = %+v, %v", shown.Crews, err)
	}
	if waiting.agreements[0].State != domain.CrewAgreementPending {
		t.Errorf("an agreement fell before the crew is removed: %+v", waiting.agreements[0])
	}
	if told := store.told[helper.SessionID]; !strings.Contains(told, "once the seats concerned are ready") {
		t.Errorf("the author was told %q", told)
	}
	if !strings.Contains(store.told[52], "The crew is removed: you go on with your task") {
		t.Errorf("the seat was told %q", store.told[52])
	}
	if _, err := service.ReadyForAgent(ctx, store.actAs(1, "billing", 52), 1, "", false); err != nil || store.crews[0].RemovedAt == nil || len(store.stopping) != 0 || store.opened[0].isClosed {
		t.Errorf("removed: %v, %+v, stopping %v", err, store.crews[0], store.stopping)
	}
	if waiting.agreements[0].State != domain.CrewAgreementNotMade {
		t.Errorf("an agreement of the removed crew still waits: %+v", waiting.agreements[0])
	}
}

func TestAnAgentAsksToInstallAndToValidate(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	setup := CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, Reason: "The shop opens"}
	installed, err := service.Install(ctx, helper, setup)
	if err != nil || installed.Request == nil || len(store.crews) != 0 || len(store.opened) != 0 {
		t.Fatalf("install = %+v, %v", installed.Request, err)
	}
	if _, err := service.Accept(ctx, alice, installed.Request.ID, Decision{}); err != nil || len(store.crews) != 1 || store.crews[0].Name != "Shop" || len(store.changes[0].Crews) != 1 {
		t.Fatalf("accepted = %+v, %v", store.crews, err)
	}
	if len(store.opened) != 1 || store.opened[0].origin.CrewID != 1 || len(store.opened[0].pins) != 1 || store.opened[0].pins[0].DocumentID != 7 {
		t.Errorf("an accepted crew opened %+v", store.opened)
	}
	validation, err := service.Validate(ctx, helper, structure, 1, 0, Decision{Reason: "It held a week"})
	if err != nil || validation.Request == nil || store.records[0].LastValidated != 0 {
		t.Fatalf("validate = %+v, %v", validation.Request, err)
	}
	if _, err := service.Accept(ctx, alice, validation.Request.ID, Decision{}); err != nil || store.records[0].LastValidated != 1 {
		t.Fatalf("accepted = %+v, %v", store.records[0], err)
	}
	same := supportDraft()
	same.Plan.Threads[0].Goal = "Follow the work"
	same.Reason = "Nothing new"
	if _, err := service.Save(ctx, helper, structure, 1, same, false); err == nil {
		t.Error("a version without a change is stored")
	}
}

func TestFirstValidationCardHasNoPreviousVersionAndSubsequentKeepsDiff(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, helper, supportDraft())

	firstAsk, err := service.Validate(ctx, helper, structure, 1, 0, Decision{Reason: "Ready for first validation"})
	if err != nil || firstAsk.Request == nil || firstAsk.Request.BaseVersion != 0 {
		t.Fatalf("first validate = %+v, %v", firstAsk.Request, err)
	}
	cards, err := service.PendingRequests(ctx, alice.UserID)
	if err != nil || len(cards) != 1 {
		t.Fatalf("first cards = %+v, %v", cards, err)
	}
	firstCard := cards[0]
	if firstCard.Before != nil || firstCard.After == nil || *firstCard.After != (VersionRef{StructureID: structure, Number: 1}) ||
		firstCard.SessionsBefore != (domain.PlanCount{}) || firstCard.SessionsAfter.AtMost != 1 ||
		firstCard.Comparison.Effect != domain.StructureEffectWidens || len(firstCard.Comparison.Changes) == 0 {
		t.Fatalf("first card = %+v", firstCard)
	}
	if _, err := service.Accept(ctx, alice, firstAsk.Request.ID, Decision{}); err != nil || store.records[0].LastValidated != 1 {
		t.Fatalf("accept first validation = %+v, %v", store.records[0], err)
	}

	if _, err := service.Save(ctx, alice, structure, 1, widerDraft(3), false); err != nil {
		t.Fatalf("save v2: %v", err)
	}
	secondAsk, err := service.Validate(ctx, helper, structure, 2, 1, Decision{Reason: "Needs more seats"})
	if err != nil || secondAsk.Request == nil || secondAsk.Request.BaseVersion != 1 {
		t.Fatalf("second validate = %+v, %v", secondAsk.Request, err)
	}
	nextCards, err := service.PendingRequests(ctx, alice.UserID)
	if err != nil || len(nextCards) != 1 {
		t.Fatalf("second cards = %+v, %v", nextCards, err)
	}
	secondCard := nextCards[0]
	if secondCard.Before == nil || *secondCard.Before != (VersionRef{StructureID: structure, Number: 1}) ||
		secondCard.After == nil || *secondCard.After != (VersionRef{StructureID: structure, Number: 2}) ||
		secondCard.SessionsBefore.AtMost != 1 || secondCard.SessionsAfter.AtMost != 3 ||
		secondCard.Comparison.Effect != domain.StructureEffectWidens {
		t.Fatalf("second card = %+v", secondCard)
	}
	if _, err := service.Accept(ctx, alice, secondAsk.Request.ID, Decision{}); err != nil || store.records[0].LastValidated != 2 {
		t.Fatalf("accept second validation = %+v, %v", store.records[0], err)
	}
}

func TestTheVersionShownSaysWhatWasAskedAboutIt(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	waiting, err := service.Read(ctx, alice, 1)
	if err != nil || waiting.VersionRequest == nil || waiting.VersionRequest.State != domain.StructureChangePending || len(waiting.VersionRequest.Crews) != 2 || waiting.Record.FollowedVersion() != 1 {
		t.Fatalf("waiting = %+v, %v", waiting.VersionRequest, err)
	}
	seen, err := service.Read(ctx, helper, 1)
	if err != nil || len(seen.VersionRequest.Crews) != 1 || seen.VersionRequest.HiddenCrews != 1 {
		t.Errorf("seen by an agent = %+v, %v", seen.VersionRequest, err)
	}
	if followed, err := service.ReadVersion(ctx, alice, 1, 1); err != nil || followed.VersionRequest != nil {
		t.Errorf("the followed version = %+v, %v", followed.VersionRequest, err)
	}
	if err := service.Refuse(ctx, alice, 3, "Too many"); err != nil {
		t.Fatalf("refuse: %v", err)
	}
	refused, err := service.Read(ctx, alice, 1)
	if err != nil || refused.VersionRequest == nil || refused.VersionRequest.State != domain.StructureChangeRefused || refused.VersionRequest.Answer.Reason != "Too many" {
		t.Errorf("refused = %+v, %v", refused.VersionRequest, err)
	}
	validated, err := service.Validate(ctx, alice, 1, 2, 0, Decision{})
	if err != nil || validated.VersionRequest != nil || validated.Record.FollowedVersion() != 2 {
		t.Errorf("validated by the owner = %+v, %v", validated.VersionRequest, err)
	}
	if store.changes[2].State != domain.StructureChangeRefused {
		t.Errorf("the refused request was rewritten: %+v", store.changes[2])
	}
}

func TestAnAgentIsAnsweredWithoutTheNamesItMayNotSee(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	for _, name := range []string{"Shop", "Bakery"} {
		if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: name, Mode: domain.CrewObserves}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	store.caller.CrewID = 2
	asked, err := service.Save(ctx, helper, structure, 1, widerDraft(3), false)
	if err != nil || len(asked.Request.Crews) != 1 || asked.Request.Crews[0].CrewName != "Bakery" || asked.Request.HiddenCrews != 1 || len(store.changes[2].Crews) != 2 {
		t.Errorf("asked = %+v, %v, kept %+v", asked.Request, err, store.changes)
	}
}

func TestAnAgentAsksToSwitchAMode(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	_, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, " ")
	wantRefusal(t, "without a reason", err, apiv3.CodeInvalidField)
	_, err = service.SwitchMode(ctx, helper, 1, domain.CrewObserves, "Why not")
	wantRefusal(t, "the same mode", err, apiv3.CodeAlreadyDone)
	asked, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, "It held a week")
	if err != nil || asked.Request == nil || store.crews[0].Mode != domain.CrewObserves {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	cards, err := service.PendingRequests(ctx, alice.UserID)
	if err != nil || len(cards) != 2 {
		t.Fatalf("cards = %+v, %v", cards, err)
	}
	card := cards[1]
	if card.ModeBefore != domain.CrewObserves || card.ModeAfter != domain.CrewBlocks || *card.Before != (VersionRef{StructureID: 1, Number: 1}) || *card.After != *card.Before ||
		len(card.Crews) != 1 || card.Comparison.Effect != domain.StructureEffectNone || cards[0].ModeAfter != "" {
		t.Errorf("card = %+v", card)
	}

	removal, err := service.Remove(ctx, helper, 1, Decision{Reason: "The shop closed"})
	if err != nil || removal.Request == nil || store.changes[3].State != domain.StructureChangeOutdated {
		t.Fatalf("one request waits for a crew = %+v, %v", store.changes[3], err)
	}
	again, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, "It held a week")
	if err != nil || store.changes[4].State != domain.StructureChangeOutdated {
		t.Fatalf("asked again = %+v, %v", again.Request, err)
	}
	if _, err := service.Accept(ctx, alice, 3, Decision{}); err != nil || store.changes[5].State != domain.StructureChangeOutdated {
		t.Fatalf("the request about the mode outlives a newer version: %v, %+v", err, store.changes[5])
	}
	_, err = service.Accept(ctx, alice, again.Request.ID, Decision{})
	wantRefusal(t, "accept it all the same", err, apiv3.CodeAlreadyResolved)
	last, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, "It held a week")
	if err != nil || last.Request == nil {
		t.Fatalf("asked on the newer version = %+v, %v", last.Request, err)
	}
	if _, err := service.Accept(ctx, alice, last.Request.ID, Decision{}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if store.crews[0].Mode != domain.CrewBlocks || store.crews[0].Version != 2 || store.crews[1].Mode != domain.CrewObserves || !strings.Contains(store.told[helper.SessionID], `the crew "Shop" is now in block mode`) {
		t.Errorf("switched = %+v, told %q", store.crews, store.told[helper.SessionID])
	}
	if settled := store.changes[6]; settled.Crews[0].FormerMode != domain.CrewObserves || settled.Crews[0].Mode != domain.CrewBlocks || settled.State != domain.StructureChangeApplied {
		t.Errorf("settled = %+v", settled)
	}
}

func TestAModeThatTheOwnerSwitchesOutdatesTheRequest(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	if _, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, "It held a week"); err != nil {
		t.Fatalf("ask: %v", err)
	}
	if _, err := service.SwitchMode(ctx, alice, 1, domain.CrewBlocks, ""); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if store.changes[3].State != domain.StructureChangeOutdated || store.changes[2].State != domain.StructureChangePending {
		t.Errorf("changes = %+v", store.changes)
	}
}

func TestTheScreensAreToldOnceAChangeIsWritten(t *testing.T) {
	service, store := benchWithARequest(t)
	ctx := context.Background()
	for name, example := range map[string]struct {
		call func() error
		want int
	}{
		"a reading":         {func() error { _, err := service.Read(ctx, alice, 1); return err }, 0},
		"a refused gesture": {func() error { return service.Refuse(ctx, helper, 3, "") }, 0},
		"a request": {func() error {
			_, err := service.SwitchMode(ctx, helper, 1, domain.CrewBlocks, "It held a week")
			return err
		}, 1},
	} {
		store.signals = nil
		if err := example.call(); (err != nil) != (name == "a refused gesture") || len(store.signals) != example.want {
			t.Errorf("%s: %v, signals %v", name, err, store.signals)
		}
	}
	store.signals = nil
	if _, err := service.Save(ctx, alice, 1, 2, widerDraft(2), false); err != nil {
		t.Fatalf("the owner changes the draft: %v", err)
	}
	store.changes[2].State = domain.StructureChangePending
	_, err := service.Accept(ctx, alice, 3, Decision{})
	wantRefusal(t, "accept an outdated request", err, apiv3.CodeStaleVersion)
	if err := service.Refuse(ctx, alice, 3, ""); err == nil {
		t.Error("an answered request is answered again")
	}
	const signal = "user_1 structures.changed"
	if !slices.Equal(store.signals, []string{signal, signal}) {
		t.Errorf("signals = %v", store.signals)
	}
}
