package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestBuildCrewRemovalPreview(t *testing.T) {
	now := time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC)
	fresh := now.Add(-10 * time.Second)
	stale := now.Add(-30 * time.Minute)
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "lead", Name: "Team lead"},
			{Key: "desk", Name: "Front desk"},
		},
	}
	crew := Crew{ID: 8, StructureID: 5, Version: 2, Name: "Shop"}
	facts := CrewRemovalFacts{
		ActiveCrewCount:   2,
		WaitingRemoval:    true,
		PendingAgreements: 1,
		OpenRequests:      4,
		ScheduledWakeups:  3,
		Sessions: []CrewRemovalSessionFact{
			{SessionID: 10, ActionID: 100, Seat: "lead", Handle: "claude@work#aaaaa", Role: "Lead", MachineName: "work", ConnectorSeenAt: &fresh, IsLaunched: true, OpenRequests: 2},
			{SessionID: 11, ActionID: 101, CountsFor: "desk", Handle: "codex@home#bbbbb", MachineName: "home", ConnectorSeenAt: &stale, IsAsleep: true, IsLaunched: true},
			{ActionID: 102, Seat: "desk", MachineName: "remote", ConnectorSeenAt: &stale, IsLaunched: true},
			{SessionID: 12, Seat: "desk", Handle: "gemini@offline#ccccc", MachineName: "offline-manual", ConnectorSeenAt: &stale, IsLaunched: false, OpenRequests: 1},
		},
		Threads: []CrewRemovalThreadFact{
			{ThreadID: 20, Subject: "Daily", PlanObject: CrewRemovalThreadObjectThread, PlanKey: "daily", IsOpen: true, OpenRequests: 2, HasExternalParticipants: true},
			{ThreadID: 21, Subject: "Incident", PlanObject: CrewRemovalThreadObjectTemplate, PlanKey: "incident", IsOpen: true},
			{ThreadID: 22, Subject: "Already closed", PlanObject: CrewRemovalThreadObjectTemplate, PlanKey: "incident", IsOpen: false},
			{ThreadID: 23, Subject: "Linked", PlanObject: CrewRemovalThreadObjectThread, PlanKey: "linked", IsLinked: true, IsOpen: true},
		},
	}

	preview := BuildCrewRemovalPreview(crew, "Support", plan, facts, now)
	if preview.CrewID != 8 || preview.CrewName != "Shop" || preview.StructureID != 5 || preview.StructureName != "Support" ||
		preview.ActiveCrewCount != 2 || !preview.WaitingRemoval ||
		preview.PendingAgreements != 1 || preview.OpenRequests != 4 || preview.ScheduledWakeups != 3 {
		t.Fatalf("preview header = %+v", preview)
	}
	if len(preview.StoppingSessions) != 3 {
		t.Fatalf("stopping = %+v, want 3", preview.StoppingSessions)
	}
	if got := preview.StoppingSessions[0]; got.SeatName != "Team lead" || got.State != CrewRemovalSessionActive || got.MachineOffline || got.OpenRequests != 2 {
		t.Errorf("stopping[0] = %+v", got)
	}
	if got := preview.StoppingSessions[1]; got.CountsForName != "Front desk" || got.State != CrewRemovalSessionAsleep || !got.MachineOffline {
		t.Errorf("stopping[1] = %+v", got)
	}
	if got := preview.StoppingSessions[2]; got.SeatName != "Front desk" || got.State != CrewRemovalSessionLaunching || !got.MachineOffline || got.ActionID != 102 {
		t.Errorf("stopping[2] = %+v", got)
	}
	if len(preview.FreedSessions) != 1 || preview.FreedSessions[0].SessionID != 12 || !preview.FreedSessions[0].MachineOffline {
		t.Errorf("freed = %+v", preview.FreedSessions)
	}
	if !slices.Equal(preview.OfflineMachines, []string{"home", "remote"}) {
		t.Errorf("offline_machines = %v, want [home remote]", preview.OfflineMachines)
	}
	if len(preview.ClosingThreads) != 2 || preview.ClosingThreads[0].ThreadID != 20 || !preview.ClosingThreads[0].HasExternalParticipants ||
		preview.ClosingThreads[1].ThreadID != 21 || preview.ClosingThreads[1].PlanObject != CrewRemovalThreadObjectTemplate {
		t.Errorf("closing = %+v", preview.ClosingThreads)
	}
	if len(preview.DetachedThreads) != 1 || preview.DetachedThreads[0].ThreadID != 23 {
		t.Errorf("detached = %+v", preview.DetachedThreads)
	}
}

func TestCheckCancelWaitingRemoval(t *testing.T) {
	if refusal := CheckCancelWaitingRemoval(nil); refusal == nil || refusal.Code != apiv3.CodeStructureRefuses {
		t.Errorf("nil waiting = %+v, want structure_refuses", refusal)
	}
	if refusal := CheckCancelWaitingRemoval(&WaitingCrewChange{Gesture: CrewChangeReplace}); refusal == nil || refusal.Code != apiv3.CodeStructureRefuses {
		t.Errorf("replace waiting = %+v, want structure_refuses", refusal)
	}
	if refusal := CheckCancelWaitingRemoval(&WaitingCrewChange{Gesture: CrewChangeRemove}); refusal != nil {
		t.Errorf("remove waiting = %+v, want nil", refusal)
	}
}

func TestCheckStructureArchiveDissolve(t *testing.T) {
	owner := StructureCaller{IsOwner: true}
	agent := StructureCaller{IsOwner: false}
	record := StructureRecord{ID: 5}
	crew1 := CrewAtWork{Crew: Crew{ID: 1, StructureID: 5, Name: "Shop"}}
	crew2 := CrewAtWork{Crew: Crew{ID: 2, StructureID: 5, Name: "Bakery"}}
	incoming := CrewAtWork{Crew: Crew{ID: 3, StructureID: 9, Name: "Night"}}

	if _, refusal := agent.CheckStructureArchiveDissolve(record, nil, nil, ""); refusal == nil || refusal.Code != apiv3.CodeNotOwner {
		t.Errorf("agent dissolve = %+v, want not_owner", refusal)
	}
	if only, refusal := owner.CheckStructureArchiveDissolve(record, nil, nil, ""); refusal != nil || only != nil {
		t.Errorf("0 crews = %+v, %+v", only, refusal)
	}
	if only, refusal := owner.CheckStructureArchiveDissolve(record, []CrewAtWork{crew1}, nil, ""); refusal != nil || only == nil || only.ID != 1 {
		t.Errorf("1 active crew = %+v, %+v", only, refusal)
	}
	if only, refusal := owner.CheckStructureArchiveDissolve(record, nil, []CrewAtWork{crew1}, ""); refusal != nil || only == nil || only.ID != 1 {
		t.Errorf("1 leaving crew = %+v, %+v", only, refusal)
	}
	if _, refusal := owner.CheckStructureArchiveDissolve(record, []CrewAtWork{crew1, crew2}, nil, ""); refusal == nil || refusal.Code != apiv3.CodeStructureFollowed {
		t.Errorf("2 crews = %+v, want structure_followed", refusal)
	}
	if _, refusal := owner.CheckStructureArchiveDissolve(record, []CrewAtWork{crew1}, []CrewAtWork{crew2}, ""); refusal == nil || refusal.Code != apiv3.CodeStructureFollowed {
		t.Errorf("1 active + 1 leaving = %+v, want structure_followed", refusal)
	}
	if _, refusal := owner.CheckStructureArchiveDissolve(record, []CrewAtWork{incoming}, nil, ""); refusal == nil || refusal.Code != apiv3.CodeStructureFollowed {
		t.Errorf("incoming crew = %+v, want structure_followed", refusal)
	}
}

func TestCrewRemovalEnumsValid(t *testing.T) {
	for _, state := range AllCrewRemovalSessionStates() {
		if !state.Valid() {
			t.Errorf("state %q invalid", state)
		}
	}
	if CrewRemovalSessionState("other").Valid() {
		t.Error("unknown state valid")
	}
	for _, obj := range AllCrewRemovalThreadObjects() {
		if !obj.Valid() {
			t.Errorf("object %q invalid", obj)
		}
	}
	if CrewRemovalThreadObject("seat").Valid() {
		t.Error("seat object valid for removal thread")
	}
}
