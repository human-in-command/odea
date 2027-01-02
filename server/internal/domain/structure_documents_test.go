package domain

import (
	"strings"
	"testing"
)

func TestWhatAnAgentDoesWithADocumentItCannotRead(t *testing.T) {
	const pins, lets = "a plan you write cannot pin it", "you cannot let someone else into the thread"
	daily := func(structure *Structure) *PlanThread { return &structure.Plan.Threads[1] }
	for name, example := range map[string]struct {
		change func(next *StructureSnapshot)
		want   string
	}{
		"changes a brief": {func(next *StructureSnapshot) {
			next.Structure.Plan.Seats[0].Brief = "Answer."
		}, ""},
		"removes the key": {func(next *StructureSnapshot) {
			daily(&next.Structure).Documents, next.Documents = nil, nil
		}, ""},
		"removes a participant": {func(next *StructureSnapshot) {
			daily(&next.Structure).Participants = []PlanParticipant{presentSeat("desk")}
		}, ""},
		"renames the thread": {func(next *StructureSnapshot) {
			daily(&next.Structure).Name = "Every day"
		}, ""},
		"opens a thread beside": {func(next *StructureSnapshot) {
			next.Structure.Plan.Threads[0].Participants = append(next.Structure.Plan.Threads[0].Participants, presentSeat("billing"))
		}, ""},
		"puts it under another key": {func(next *StructureSnapshot) {
			next.Documents["rates"] = 7
		}, pins},
		"pins it in another thread": {func(next *StructureSnapshot) {
			next.Structure.Plan.Threads[0].Documents = []PlanDocumentKey{"price-list"}
		}, pins},
		"pins it in a template": {func(next *StructureSnapshot) {
			next.Structure.Plan.Templates[0].Documents = []PlanDocumentKey{"price-list"}
		}, pins},
		"makes the thread a template": {func(next *StructureSnapshot) {
			next.Structure.Plan.Templates = []PlanThread{*daily(&next.Structure)}
			next.Structure.Plan.Threads = nil
		}, pins},
		"adds a participant": {func(next *StructureSnapshot) {
			daily(&next.Structure).Participants = append(daily(&next.Structure).Participants, PlanParticipant{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter})
		}, lets},
		"gives another closed one": {func(next *StructureSnapshot) {
			next.Documents["price-list"] = 8
		}, pins},
		"gives one it reads": {func(next *StructureSnapshot) {
			next.Documents["price-list"] = 9
		}, ""},
		"adds someone beside one read": {func(next *StructureSnapshot) {
			next.Documents["price-list"] = 9
			daily(&next.Structure).Participants = append(daily(&next.Structure).Participants, presentSeat("night"))
		}, ""},
	} {
		former := StructureSnapshot{Structure: supportStructure(), Documents: map[PlanDocumentKey]int64{"price-list": 7}}
		next := StructureSnapshot{Structure: supportStructure(), Documents: map[PlanDocumentKey]int64{"price-list": 7}}
		example.change(&next)
		refusal := CheckAgentDocuments(former, next, map[int64]string{9: "Hours"})
		if (refusal == nil) != (example.want == "") || (refusal != nil && !strings.Contains(refusal.Why, example.want)) {
			t.Errorf("%s: %v, want %q", name, refusal, example.want)
		}
	}
	first := StructureSnapshot{Structure: supportStructure(), Documents: map[PlanDocumentKey]int64{"price-list": 7}}
	if CheckAgentDocuments(StructureSnapshot{}, first, nil) == nil {
		t.Error("a new plan pins a document its author cannot read")
	}
}
