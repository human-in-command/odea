package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func seenCommands(folder, command, url string) ProjectCommandSet {
	return ProjectCommandSet{Project: "/repo", Folder: folder,
		Commands: []apiv3.ProjectCommand{{Server: "tracker", Command: command, URL: url}}}
}

func observed(t *testing.T, known []ProjectCommandSet, seen ProjectCommandSet) ProjectCommandSet {
	t.Helper()
	held, _, _ := ObserveProjectCommands(known, seen)
	if held == nil {
		t.Fatal("no set answers")
	}
	return *held
}

func approvedSet(t *testing.T) ProjectCommandSet {
	t.Helper()
	first := observed(t, nil, seenCommands("/repo", "print-key", "https://one.example"))
	first.ID = 1
	if first.State() != apiv3.ProjectCommandsPending {
		t.Fatalf("state = %s", first.State())
	}
	decided, refusal := DecideProjectCommands([]ProjectCommandSet{first}, ProjectCommandDecision{
		Folder: "/repo", Fingerprint: first.Fingerprint, Approve: true, DecidedBy: "owner", DecidedAt: time.Unix(10, 0)})
	if refusal != nil || len(decided) != 1 || decided[0].State() != apiv3.ProjectCommandsApproved {
		t.Fatalf("decided = %+v, %v", decided, refusal)
	}
	return decided[0]
}

func TestChangedProjectCommandsLoseTheApproval(t *testing.T) {
	approved := approvedSet(t)
	for name, seen := range map[string]ProjectCommandSet{
		"command": seenCommands("/repo", "print-other", "https://one.example"),
		"url":     seenCommands("/repo", "print-key", "https://two.example"),
	} {
		changed := observed(t, []ProjectCommandSet{approved}, seen)
		if changed.State() != apiv3.ProjectCommandsChanged {
			t.Errorf("%s: state = %s", name, changed.State())
		}
		back := observed(t, []ProjectCommandSet{changed}, seenCommands("/repo", "print-key", "https://one.example"))
		if back.State() != apiv3.ProjectCommandsChanged {
			t.Errorf("%s reverted: state = %s", name, back.State())
		}
	}
}

func TestSameProjectCommandsInAnotherFolderRecordNothing(t *testing.T) {
	approved := approvedSet(t)
	held, write, drop := ObserveProjectCommands([]ProjectCommandSet{approved},
		seenCommands("/repo/tree", "print-key", "https://one.example"))
	if held == nil || held.State() != apiv3.ProjectCommandsApproved || write || drop != 0 {
		t.Fatalf("held = %+v, write = %v, drop = %d", held, write, drop)
	}
}

func TestRemovedProjectCommandsForgetTheApproval(t *testing.T) {
	approved := approvedSet(t)
	held, write, drop := ObserveProjectCommands([]ProjectCommandSet{approved}, ProjectCommandSet{Project: "/repo", Folder: "/repo"})
	if held != nil || write || drop != approved.ID {
		t.Fatalf("held = %v, write = %v, drop = %d", held, write, drop)
	}
}

func TestOnlyUnseenSetsOutsideTheProjectFolderGoStale(t *testing.T) {
	now := time.Unix(0, 0).Add(100 * 24 * time.Hour)
	old, recent := now.Add(-31*24*time.Hour), now.Add(-29*24*time.Hour)
	stale := StaleProjectCommandSets([]ProjectCommandSet{
		{ID: 1, Project: "/repo", Folder: "/repo", SeenAt: old},
		{ID: 2, Project: "/repo", Folder: "/repo/gone", SeenAt: old},
		{ID: 3, Project: "/repo", Folder: "/repo/tree", SeenAt: recent},
	}, now)
	if !slices.Equal(stale, []int64{2}) {
		t.Fatalf("stale = %v", stale)
	}
}

func TestProjectCommandDecisions(t *testing.T) {
	approved := approvedSet(t)
	known := []ProjectCommandSet{approved}
	_, refusal := DecideProjectCommands(known, ProjectCommandDecision{Folder: "/repo", Fingerprint: "stale", Approve: true})
	if refusal == nil || refusal.Code != apiv3.CodeStaleVersion {
		t.Fatalf("stale fingerprint: %v", refusal)
	}
	withdrawn, refusal := DecideProjectCommands(known, ProjectCommandDecision{Folder: "/repo", Fingerprint: approved.Fingerprint})
	if refusal != nil || withdrawn[0].State() != apiv3.ProjectCommandsPending {
		t.Fatalf("withdrawn = %+v, %v", withdrawn, refusal)
	}
}
