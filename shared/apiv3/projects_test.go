package apiv3

import (
	"encoding/json"
	"testing"
)

func TestProjectClosedLists(t *testing.T) {
	for _, k := range AllDriftKinds() {
		if !k.Valid() {
			t.Fatalf("DriftKind(%q) invalid", k)
		}
	}
	if DriftKind("unknown").Valid() {
		t.Fatal("DriftKind(\"unknown\") must be invalid")
	}

	for _, k := range AllPreflightIssueKinds() {
		if !k.Valid() {
			t.Fatalf("PreflightIssueKind(%q) invalid", k)
		}
	}
	if PreflightIssueKind("unknown").Valid() {
		t.Fatal("PreflightIssueKind(\"unknown\") must be invalid")
	}

	for _, k := range AllMachineKinds() {
		if !k.Valid() {
			t.Fatalf("MachineKind(%q) invalid", k)
		}
	}
	if MachineKind("unknown").Valid() {
		t.Fatal("MachineKind(\"unknown\") must be invalid")
	}

	for _, k := range AllSheetAuthorKinds() {
		if !k.Valid() {
			t.Fatalf("SheetAuthorKind(%q) invalid", k)
		}
	}
	if SheetAuthorKind("unknown").Valid() {
		t.Fatal("SheetAuthorKind(\"unknown\") must be invalid")
	}

	for _, s := range AllRepoProposalStatuses() {
		if !s.Valid() {
			t.Fatalf("RepoProposalStatus(%q) invalid", s)
		}
	}
	if RepoProposalStatus("unknown").Valid() {
		t.Fatal("RepoProposalStatus(\"unknown\") must be invalid")
	}

	for _, s := range AllRepoProposalStates() {
		if !s.Valid() {
			t.Fatalf("RepoProposalState(%q) invalid", s)
		}
	}
	if RepoProposalState("unknown").Valid() {
		t.Fatal("RepoProposalState(\"unknown\") must be invalid")
	}
}

func TestProjectResponseRoundTrip(t *testing.T) {
	hint := "try another keyword"
	proj := ProjectView{
		ID:             7,
		CanonicalKey:   "forge.example.org/org/alpha",
		KeyAliases:     []string{},
		Spaces:         []string{},
		DisplayName:    "personal/alpha",
		Status:         ProjectStatusActive,
		CurrentVersion: 2,
		CreatedAt:      "2026-12-20T10:00:00Z",
		UpdatedAt:      "2026-12-20T10:00:00Z",
		ActiveAgents:   []ActiveAgent{},
		Presences:      []Presence{},
		Drifts:         []Drift{},
		Sheet: &SheetVersion{
			ID:              11,
			RepositoryID:    7,
			Version:         2,
			Title:           "Alpha",
			Mission:         "Alpha service.",
			WhatToAsk:       []string{"fix a bug"},
			OutOfScope:      []string{},
			Status:          ProjectStatusActive,
			References:      []ReferenceEntry{},
			AuthorKind:      SheetAuthorKindAgent,
			PreflightOK:     true,
			PreflightIssues: []PreflightIssue{},
			CreatedAt:       "2026-12-20T10:00:00Z",
		},
	}

	raw, err := json.Marshal(ProjectListResponse{Items: []ProjectView{proj}, Count: 1})
	if err != nil {
		t.Fatal(err)
	}
	var gotList ProjectListResponse
	if err := json.Unmarshal(raw, &gotList); err != nil {
		t.Fatal(err)
	}
	if gotList.Count != 1 || len(gotList.Items) != 1 || gotList.Items[0].Sheet == nil || gotList.Items[0].Sheet.Title != "Alpha" {
		t.Fatalf("unexpected ProjectListResponse round-trip: %+v", gotList)
	}

	whRaw, err := json.Marshal(WhoHandlesResponse{
		Topic:   "proxy",
		Results: []WhoHandlesResult{{RepositoryID: 7, DisplayName: "personal/alpha", Machines: []RepoMachineSummary{{Machine: "box1", Online: true}}, ReferredBy: []string{}}},
		Hint:    &hint,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotWH WhoHandlesResponse
	if err := json.Unmarshal(whRaw, &gotWH); err != nil {
		t.Fatal(err)
	}
	if gotWH.Topic != "proxy" || len(gotWH.Results) != 1 || gotWH.Hint == nil || *gotWH.Hint != hint {
		t.Fatalf("unexpected WhoHandlesResponse round-trip: %+v", gotWH)
	}

	propRaw, err := json.Marshal(ProposeRepositoryResponse{
		Status:    RepoProposalStatusPending,
		MachineID: 3,
		Machine:   "box1",
		Key:       "/srv/alpha",
		Path:      "/srv/alpha",
		Name:      "alpha",
		State:     RepoProposalStateDetected,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotProp ProposeRepositoryResponse
	if err := json.Unmarshal(propRaw, &gotProp); err != nil {
		t.Fatal(err)
	}
	if gotProp.Status != RepoProposalStatusPending || gotProp.State != RepoProposalStateDetected {
		t.Fatalf("unexpected ProposeRepositoryResponse round-trip: %+v", gotProp)
	}
}
