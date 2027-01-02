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

func sentBack(t *testing.T, sheet domain.StructureSheet) domain.Structure {
	t.Helper()
	text, err := domain.WriteStructureText(sheet.Version.Snapshot().Structure)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	read, refusal := domain.ReadStructureText(text)
	if refusal != nil {
		t.Fatalf("read: %s", refusal.Why)
	}
	return read
}

func TestWhatAnAgentReadsIsSentBackAsNoChange(t *testing.T) {
	service, _ := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft("Réponds à l'équipe <nuit>."))
	sheet, err := service.Sheet(ctx, helper, structure, 1)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := sentBack(t, sheet)
	_, err = service.SaveText(ctx, helper, structure, 1, text, "Same")
	wantRefusal(t, "send back what was read", err, apiv3.CodeStructureUnchanged)

	text.Plan.Seats[0].Brief = "Answer."
	saved, err := service.SaveText(ctx, helper, structure, 1, text, "Shorter")
	if err != nil || saved.Version.Number != 2 || saved.Version.Documents["rules"] != 7 || saved.ComparedWith != 1 || len(saved.Comparison.Changes) != 1 || saved.Install.Verdict != domain.StructureVerdictYes {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	_, err = service.SaveText(ctx, helper, structure, 1, text, "Late")
	wantRefusal(t, "send a text written on an older version", err, apiv3.CodeStaleVersion)
	_, err = service.SaveText(ctx, helper, structure, 9, text, "Ahead")
	wantRefusal(t, "send a text written on a version to come", err, apiv3.CodeStaleVersion)
	text.Plan.Seats = slices.Clone(text.Plan.Seats)
	slices.Reverse(text.Plan.Seats)
	if moved, err := service.SaveText(ctx, helper, structure, 2, text, "Order"); err != nil || len(moved.Comparison.Changes) != 0 {
		t.Errorf("another order = %+v, %v", moved.Comparison, err)
	}
}

func TestAnAgentPinsOnlyWhatItReads(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	open, err := service.Sheet(ctx, helper, structure, 0)
	if err != nil || open.DocumentTitles[7] != "House rules" {
		t.Fatalf("a document it reads = %v, %v", open.DocumentTitles, err)
	}
	store.closed = true
	closed, err := service.Sheet(ctx, helper, structure, 0)
	if text := domain.RenderStructureSheet(closed); err != nil || strings.Contains(text, "House rules") || !strings.Contains(text, "rules (document #7, which you cannot read)") {
		t.Errorf("a document it does not read: %v\n%s", err, text)
	}
	text := sentBack(t, closed)
	text.Plan.Seats[0].Brief = "Answer."
	saved, err := service.SaveText(ctx, helper, structure, 1, text, "Shorter")
	if err != nil || saved.Version.Documents["rules"] != 7 || saved.Install.Verdict != domain.StructureVerdictAgreement {
		t.Fatalf("a brief beside a pin that was there = %+v, %v", saved, err)
	}
	setup := CrewSetup{StructureID: structure, Version: 2, Name: "Shop", Reason: "A first shop"}
	if asked, err := service.InstallForAgent(ctx, helper, setup); err != nil || asked.Request == nil || asked.Request.State != domain.StructureChangePending || len(store.crews) != 0 {
		t.Errorf("install a document it does not read = %+v, %v, crews %v", asked.Request, err, store.crews)
	}
	pinned := slices.IndexFunc(text.Plan.Threads, func(thread domain.PlanThread) bool { return len(thread.Documents) > 0 })
	text.Plan.Threads = slices.Clone(text.Plan.Threads)
	former := text.Plan.Threads[pinned].Participants
	text.Plan.Threads[pinned].Participants = append(slices.Clone(former), domain.PlanParticipant{Party: domain.PlanPartyOwnerAgents, Entry: domain.PlanParticipantMayEnter})
	_, err = service.SaveText(ctx, helper, structure, 2, text, "One more")
	wantRefusal(t, "let someone into a thread that pins it", err, apiv3.CodeInvalidField)
	if err != nil && strings.Contains(err.Error(), "House rules") {
		t.Errorf("the refusal gives the title: %v", err)
	}
	text.Plan.Threads[pinned].Participants = former
	for index := range text.Plan.Threads {
		text.Plan.Threads[index].Documents = nil
	}
	if saved, err := service.SaveText(ctx, helper, structure, 2, text, "Without it"); err != nil || len(saved.Version.Documents) != 0 {
		t.Errorf("without the document = %+v, %v", saved.Version.Documents, err)
	}
}

func TestTheHolderOfASeatReadsTheLoadUnderIt(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.loads = map[domain.SeatKey][]domain.SeatHolderLoad{"billing": {{Session: "claude@workstation#bbbbb", OpenRequests: 2}}}
	store.caller.CrewID, store.caller.Seat = 1, "desk"
	above, err := service.Sheet(ctx, helper, structure, 0)
	if err != nil || len(above.Crews) != 1 || len(above.Crews[0].Under) != 1 || above.Crews[0].Under[0].Holders[0].OpenRequests != 2 || !slices.Equal(store.weighed, []domain.SeatKey{"billing"}) {
		t.Errorf("above = %+v, %v, weighed %v", above.Crews, err, store.weighed)
	}
	store.caller.Seat, store.weighed = "billing", nil
	if below, err := service.Sheet(ctx, helper, structure, 0); err != nil || len(below.Crews[0].Under) != 0 || store.weighed != nil {
		t.Errorf("below = %+v, %v", below.Crews, err)
	}
	store.caller.CrewID, store.caller.Seat = 0, ""
	apart, err := service.Sheet(ctx, helper, structure, 0)
	if err != nil || len(apart.Crews) != 0 || apart.HiddenCrews != 1 || !strings.Contains(domain.RenderStructureSheet(apart), "crews you may not see: 1") {
		t.Errorf("apart = %+v, %v", apart, err)
	}
}

func TestACrewSetUpByAnAgentObserves(t *testing.T) {
	service, store := newBench()
	structure := created(t, service, helper, twoSeatDraft(""))
	sheet, err := service.InstallForAgent(context.Background(), helper, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewBlocks})
	if err != nil || store.crews[0].Mode != domain.CrewObserves {
		t.Errorf("installed = %+v, %v", store.crews, err)
	}
	if text := domain.RenderStructureInstalled(sheet); !strings.HasPrefix(text, "The crew \"Shop\" (#1) is installed, and observes.\nNo agent was started: this draft crew stays empty until the owner fills it.\n\nStructure #1 ") {
		t.Errorf("the answer does not start with the crew:\n%s", text)
	}
}

func TestWhatIsWrittenIsToldEvenWhenItIsNotReadBack(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	store.unread = errors.New("the database went away")
	draft := twoSeatDraft("")
	text := domain.Structure{Name: draft.Name, Purpose: draft.Purpose, Plan: draft.Plan}
	for index := range text.Plan.Threads {
		text.Plan.Threads[index].Documents = nil
	}
	const done = "This is done, so do not send it again. Only reading it back failed: odea structure 1 shows it."
	first, err := service.CreateFromText(ctx, helper, text, "")
	if told := domain.RenderStructureSaved(first); err != nil || first.Record.ID != 1 || !strings.Contains(told, "version 1 is saved as a draft.\n"+done) {
		t.Fatalf("created = %v\n%s", err, told)
	}
	text.Purpose = "Answers at night"
	second, err := service.SaveText(ctx, helper, 1, 1, text, "Nights")
	if told := domain.RenderStructureSaved(second); err != nil || second.Version.Purpose != text.Purpose || !strings.Contains(told, "version 2 is saved as a draft.\n"+done) {
		t.Errorf("saved = %v\n%s", err, told)
	}
	installed, err := service.InstallForAgent(ctx, helper, CrewSetup{StructureID: 1, Version: 2, Name: "Shop"})
	if told := domain.RenderStructureInstalled(installed); err != nil || len(store.crews) != 1 || told != "The crew \"Shop\" (#1) is installed, and observes.\nNo agent was started: this draft crew stays empty until the owner fills it.\n\n"+done {
		t.Errorf("installed = %v\n%s", err, told)
	}
	store.caller.CrewID = 1
	asked, err := service.RemoveForAgent(ctx, helper, 1, "The shop closed")
	if told := domain.RenderStructureInstalled(asked); err != nil || asked.Request == nil || !strings.Contains(told, "request #") {
		t.Errorf("asked = %v\n%s", err, told)
	}
	if _, err := service.SaveText(ctx, helper, 1, 1, text, "Late"); err == nil {
		t.Error("a refusal is told as done")
	}
	if _, err := service.Create(ctx, alice, twoSeatDraft(""), domain.StructureLayout{}); !errors.Is(err, store.unread) {
		t.Errorf("the screen is told %v", err)
	}
}

func TestAnAgentAsksTheOwnerToValidate(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	_, err := service.ValidateForAgent(ctx, helper, structure, 1, " ")
	wantRefusal(t, "ask without a reason", err, apiv3.CodeInvalidField)
	asked, err := service.ValidateForAgent(ctx, helper, structure, 1, "It held two weeks")
	if err != nil || asked.Request == nil || asked.Request.Gesture != domain.CrewChangeValidate || asked.Record.LastValidated != 0 {
		t.Fatalf("asked = %+v, %v", asked, err)
	}
	if _, err := service.Accept(ctx, alice, asked.Request.ID, Decision{}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if sheet, err := service.Sheet(ctx, helper, structure, 1); err != nil || sheet.Version.State() != domain.StructureVersionValidated || store.told[helper.SessionID] == "" {
		t.Errorf("after the yes = %+v, %v, told %v", sheet.Version, err, store.told)
	}
}

func TestAnAgentAsksAboutItsCrew(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	first, second := created(t, service, alice, twoSeatDraft("")), created(t, service, alice, supportDraft())
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: first, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	_, err := service.RemoveForAgent(ctx, helper, 1, "The shop closed")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a crew it may not see: %v", err)
	}
	store.caller.CrewID = 1
	var last int64
	for name, ask := range map[string]func() (domain.StructureSheet, error){
		"remove": func() (domain.StructureSheet, error) {
			return service.RemoveForAgent(ctx, helper, 1, "The shop closed")
		},
		"replace": func() (domain.StructureSheet, error) {
			return service.ReplaceForAgent(ctx, helper, 1, second, "Simpler")
		},
		"mode": func() (domain.StructureSheet, error) {
			return service.SwitchModeForAgent(ctx, helper, 1, domain.CrewBlocks, "Two weeks without a wrong refusal")
		},
	} {
		asked, err := ask()
		if err != nil || asked.Request == nil || asked.Request.State != domain.StructureChangePending {
			t.Fatalf("%s = %+v, %v", name, asked.Request, err)
		}
		waiting, err := service.PendingRequests(ctx, alice.UserID)
		if err != nil || len(waiting) != 1 || waiting[0].Request.ID != asked.Request.ID || asked.Request.ID == last {
			t.Errorf("%s: one request waits for a crew, got %+v, %v", name, waiting, err)
		}
		last = asked.Request.ID
	}
	if crew := store.crews[0]; crew.Mode != domain.CrewObserves || crew.StructureID != first || crew.RemovedAt != nil {
		t.Errorf("a request changed the crew: %+v", crew)
	}
	_, err = service.SwitchModeForAgent(ctx, helper, 1, domain.CrewBlocks, "")
	wantRefusal(t, "ask without a reason", err, apiv3.CodeInvalidField)
}

func TestALiaisonSessionReadsNoStructure(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, twoSeatDraft(""))
	store.caller.IsLiaison = true
	text := domain.Structure{Name: "Mine"}
	for name, call := range map[string]func() error{
		"list":   func() error { _, err := service.ListForAgent(ctx, helper); return err },
		"read":   func() error { _, err := service.Sheet(ctx, helper, structure, 0); return err },
		"create": func() error { _, err := service.CreateFromText(ctx, helper, text, ""); return err },
		"save":   func() error { _, err := service.SaveText(ctx, helper, structure, 1, text, ""); return err },
		"mode": func() error {
			_, err := service.SwitchModeForAgent(ctx, helper, 1, domain.CrewBlocks, "Ready")
			return err
		},
		"replace":  func() error { _, err := service.ReplaceForAgent(ctx, helper, 1, structure, "Ready"); return err },
		"remove":   func() error { _, err := service.RemoveForAgent(ctx, helper, 1, "Ready"); return err },
		"validate": func() error { _, err := service.ValidateForAgent(ctx, helper, structure, 1, "Ready"); return err },
		"install": func() error {
			_, err := service.InstallForAgent(ctx, helper, CrewSetup{StructureID: structure})
			return err
		},
	} {
		wantRefusal(t, name, call(), apiv3.CodeAccessDenied)
	}
	if len(store.records) != 1 {
		t.Error("a liaison session wrote a structure")
	}
}
