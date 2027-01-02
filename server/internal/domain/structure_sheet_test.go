package domain

import (
	"strings"
	"testing"
)

func supportSheet() StructureSheet {
	structure := supportStructure()
	repository := int64(12)
	return StructureSheet{
		Record: StructureRecord{ID: 5, Name: structure.Name, LastVersion: 4, LastValidated: 3},
		Version: StructureVersion{
			StructureID: 5, Number: 4, Name: structure.Name, Purpose: structure.Purpose, Plan: structure.Plan, Documents: map[PlanDocumentKey]int64{"price-list": 7},
		},
		DocumentTitles: map[int64]string{7: "Prices"},
		Crews: []StructureSheetCrew{{
			Crew: CrewAtWork{Crew: Crew{ID: 8, StructureID: 5, Version: 3, RepositoryID: &repository, Name: "Shop", Mode: CrewObserves}},
			Plan: structure.Plan, Holders: map[SeatKey][]string{"desk": {"claude@workstation#aaaaa"}}, OwnSeat: "desk",
			Under: []StructureSeatLoad{{Seat: "billing", Holders: []SeatHolderLoad{{Session: "claude@workstation#bbbbb", OpenRequests: 2, Load: WelcomeSeatLoad{Received: 3}}}}},
		}},
		HiddenCrews: 2, ComparedWith: 3, Comparison: &StructureComparison{},
		Human: WelcomeAskHuman{Name: ptrStr("Alice")},
	}
}

func TestRenderStructureSheet(t *testing.T) {
	sheet := supportSheet()
	text := RenderStructureSheet(sheet)
	for _, want := range []string{
		`Structure #5 "Support": Answer the customers of a shop.`,
		`version 4, draft; version 3 is validated, and crews follow it`,
		`, at the top: level`, `, under desk: level from standard to`, `reinforced past 3 open requests per session`,
		`  brief: Sort the requests of {name}.`,
		`pinned: price-list (document #7 "Prices")`,
		`- invoice "One invoice": billing`, `may enter: desk`, `the outside`, `closes after a reply from desk`,
		"- #8 \"Shop\", project #12, version 3, observe\n  desk: claude@workstation#aaaaa\n  billing: nobody",
		`  - billing, claude@workstation#bbbbb: 2 open requests · since this place was taken, 3 messages received in the threads it is still in and none sent`,
		`- crews you may not see: 2`,
		`Compared with version 3: nothing changes for the crews.`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, text)
		}
	}
	sheet.Crews[0].Under[0].Holders = nil
	if text := RenderStructureSheet(sheet); !strings.Contains(text, "  The load of the seats under your seat desk:\n  - nobody holds them") {
		t.Errorf("empty seats are not told:\n%s", text)
	}
	sheet.Comparison.Changes = []StructureChange{{Kind: StructureChangeEdited, Object: StructureObjectSeat, Key: "desk", Field: "held_by", Effect: StructureEffectTightens}}
	if text := RenderStructureSheet(sheet); !strings.Contains(text, "Compared with version 3:\n- edited seat desk, held_by (tightens)") {
		t.Errorf("the change is not told:\n%s", text)
	}
	sheet.Record.ArchivedAt = &sheet.Version.CreatedAt
	if text := RenderStructureSheet(sheet); !strings.Contains(text, "version 4, draft, archived; version 3") || !strings.Contains(text, "\nThis structure is archived: ask the owner to restore it, or duplicate it") {
		t.Errorf("the archive is not told:\n%s", text)
	}
}

func TestRenderStructureSaved(t *testing.T) {
	for name, check := range map[string]struct {
		change func(*StructureSheet)
		want   string
	}{
		"beside a validated version": {func(*StructureSheet) {}, "Crews stay on version 3 until the owner validates this one. To ask for it: odea structure validate 5 --version 4 --reason \"<why>\"."},
		"followed":                   {func(sheet *StructureSheet) { sheet.Record.LastValidated, sheet.Crews[0].Crew.Version = 0, 4 }, "It already applies to 1 crew."},
		"alone": {func(sheet *StructureSheet) {
			sheet.Record.LastValidated, sheet.Crews, sheet.Install = 0, nil, allowGesture(StructureReasonForeseen)
		}, "odea crew install 5 --version 4"},
		"with the owner": {func(sheet *StructureSheet) {
			sheet.Record.LastValidated, sheet.Crews, sheet.Install = 0, nil, CheckDraftWithoutOwner(sheet.Version.Plan)
		}, "it opens the outside (thread \"One invoice\"). Propose the structure to the owner, who may validate it. To ask for it: odea structure validate 5"},
		"after a yes of the owner": {func(sheet *StructureSheet) {
			sheet.Record.LastValidated, sheet.Crews, sheet.Install = 0, nil, askOwner("Someone else wrote it.")
		}, "Someone else wrote it. Installing it asks the owner first: odea crew install 5 --version 4 --name \"<crew name>\" --reason \"<why>\""},
		"while a request waits": {func(sheet *StructureSheet) {
			sheet.Record.LastValidated = 0
			sheet.Request = &StructureChangeRecord{ID: 12, Gesture: CrewChangeEditDraft, Version: 4, BaseVersion: 3}
		}, "request #12 waits for them. Crews stay on version 3 until they agree. The answer reaches you in this session."},
		"unfinished": {func(sheet *StructureSheet) {
			sheet.Missing = ValidateStructure(Structure{Name: "Support"})
		}, "Not ready to be put to work: What the structure is for"},
	} {
		sheet := supportSheet()
		check.change(&sheet)
		if text := RenderStructureSaved(sheet); !strings.Contains(text, check.want) || !strings.Contains(text, "version 4 is saved as a draft") {
			t.Errorf("%s: want %q:\n%s", name, check.want, text)
		}
	}
}

func TestRenderStructureList(t *testing.T) {
	text := RenderStructureList([]StructureRecord{{ID: 5, Name: "Support", Purpose: "Answers", LastVersion: 4, LastValidated: 3}, {ID: 6, Name: "Night", LastVersion: 1, LastValidated: 1}})
	if want := "#5 \"Support\", version 4, draft (version 3 is validated): Answers\n#6 \"Night\", version 1, validated"; text != want {
		t.Errorf("list = %q, want %q", text, want)
	}
	if !strings.Contains(RenderStructureList(nil), "odea structure new") {
		t.Error("an empty list does not say how to start")
	}
}

func TestARequestIsToldInsteadOfTheSheet(t *testing.T) {
	sheet := supportSheet()
	if RenderStructureInstalled(sheet) != RenderStructureSheet(sheet) || RenderStructureAsked(sheet) != RenderStructureSheet(sheet) {
		t.Error("a change made at once does not show the sheet")
	}
	sheet.Request = &StructureChangeRecord{ID: 12, Gesture: CrewChangeInstall, Version: 4}
	if text := RenderStructureInstalled(sheet); text != "Asked, and the owner decides: request #12 waits for them. The crew is not installed until they agree. The answer reaches you in this session." {
		t.Errorf("install: %s", text)
	}
	sheet.Request.Gesture = CrewChangeValidate
	if text := RenderStructureAsked(sheet); !strings.HasPrefix(text, "Asked, and the owner decides: request #12 waits for them. Version 4 is not validated until they agree.") || !strings.Contains(text, "Compared with version 3:") {
		t.Errorf("validate: %s", text)
	}
}

func TestTheSheetTellsTheRequestAboutItsVersion(t *testing.T) {
	sheet := supportSheet()
	refused := &StructureChangeAnswer{Reason: "Not before spring"}
	for want, request := range map[string]StructureChangeRecord{
		"The request #12 to validate this version waits for the owner.":                             {ID: 12, Gesture: CrewChangeValidate, State: StructureChangePending},
		"The owner refused request #12 to validate this version. The owner says: Not before spring": {ID: 12, Gesture: CrewChangeValidate, State: StructureChangeRefused, Answer: refused},
		"The owner closed request #13 to have crews follow this version without an answer.":         {ID: 13, Gesture: CrewChangeEditDraft, State: StructureChangeClosed},
		"The request #13 to have crews follow this version is outdated: nothing was applied.":       {ID: 13, Gesture: CrewChangeEditDraft, State: StructureChangeOutdated},
	} {
		sheet.VersionRequest = &request
		if text := RenderStructureSheet(sheet); !strings.Contains(text, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, text)
		}
	}
	asked := StructureChangeRecord{ID: 14, Gesture: CrewChangeEditDraft, BaseVersion: 3, HiddenCrews: 2}
	if line := asked.waitingLine(); !strings.HasSuffix(line, "crews you may not see: 2.") {
		t.Errorf("hidden crews are not counted: %s", line)
	}
}

func TestARequestAboutACrewSaysWhatStays(t *testing.T) {
	crews := []StructureChangeCrew{{CrewID: 8, CrewName: "Shop", FormerMode: CrewObserves, Mode: CrewBlocks}}
	for gesture, want := range map[CrewChangeGesture]string{
		CrewChangeSwitchMode: `The crew "Shop" stays in observe until they agree.`,
		CrewChangeReplace:    `The crew "Shop" keeps its structure until they agree.`,
		CrewChangeRemove:     `The crew "Shop" stays at work until they agree.`,
	} {
		if line := (StructureChangeRecord{ID: 12, Gesture: gesture, Crews: crews}).waitingLine(); !strings.Contains(line, want) {
			t.Errorf("%s: %s", gesture, line)
		}
	}
}
