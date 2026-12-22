package domain_test

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDecideRepositoryMove(t *testing.T) {
	cases := []struct {
		name string
		in   domain.MoveInput
		want domain.RepositoryMove
	}{
		{"same path", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/home/a/app"}, domain.RepositoryMoveNone},
		{"inside declared folder", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/home/a/app/sub"}, domain.RepositoryMoveNone},
		{"nothing declared", domain.MoveInput{ArrivalPath: "/home/a/new"}, domain.RepositoryMoveNone},
		{"no arrival path", domain.MoveInput{DeclaredPath: "/home/a/app"}, domain.RepositoryMoveNone},
		{"moved, old folder idle", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app"}, domain.RepositoryMoveFollow},
		{"moved, other live session elsewhere", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app", OtherLiveFolders: []string{"/srv/app/x"}}, domain.RepositoryMoveFollow},
		{"clone: old folder still worked in", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app", OtherLiveFolders: []string{"/home/a/app/pkg"}}, domain.RepositoryMoveAmbiguous},
		{"sibling with same prefix is not inside", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app", OtherLiveFolders: []string{"/home/a/app-two"}}, domain.RepositoryMoveFollow},
		{"same basename elsewhere is a path change, never a name match", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/other/app"}, domain.RepositoryMoveFollow},
		{"same proof follows whatever the window", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app", DeclaredProof: "1:7", ArrivalProof: "1:7", OtherLiveFolders: []string{"/home/a/app"}}, domain.RepositoryMoveFollow},
		{"different proof never moves, even idle", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/srv/app", DeclaredProof: "1:7", ArrivalProof: "1:9"}, domain.RepositoryMoveAmbiguous},
		{"worktree without proof never moves a proven folder", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/tmp/wt-app", DeclaredProof: "1:7"}, domain.RepositoryMoveAmbiguous},
		{"no declared proof, worktree falls back to the live rule", domain.MoveInput{DeclaredPath: "/home/a/app", ArrivalPath: "/tmp/wt-app"}, domain.RepositoryMoveFollow},
	}
	for _, c := range cases {
		if got := domain.DecideRepositoryMove(c.in); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// Path case follows the filesystem the connector probed: one test per behaviour.
func TestDecideRepositoryMovePathCaseSensitive(t *testing.T) {
	in := domain.MoveInput{DeclaredPath: "/home/a/App", ArrivalPath: "/home/a/app", OtherLiveFolders: []string{"/home/a/App"}}
	if got := domain.DecideRepositoryMove(in); got != domain.RepositoryMoveAmbiguous {
		t.Fatalf("case-sensitive: /home/a/app is another folder than /home/a/App still worked in, got %d", got)
	}
}

func TestDecideRepositoryMovePathCaseInsensitive(t *testing.T) {
	in := domain.MoveInput{DeclaredPath: `C:\Work\App\`, ArrivalPath: "c:/work/app", CaseInsensitive: true}
	if got := domain.DecideRepositoryMove(in); got != domain.RepositoryMoveNone {
		t.Fatalf("case-insensitive: same folder, got %d", got)
	}
}

func TestCheckPresenceChange(t *testing.T) {
	base := domain.PresenceChange{ProjectName: "app", MachineName: "box", DeclaredPath: "/home/a/app", NewPath: "/srv/app"}

	if ref := domain.CheckPresenceChange(base); ref != nil {
		t.Fatalf("idle declared folder must pass, got %v", ref)
	}
	live := base
	live.OtherLiveFolders = []string{"/home/a/app/pkg"}
	ref := domain.CheckPresenceChange(live)
	if ref == nil || ref.Code != apiv3.CodeAmbiguousRepositoryMove || ref.Why == "" || !strings.Contains(ref.WhatToDo, "confirmed: true") || !strings.Contains(ref.WhatToDo, "--confirm") {
		t.Fatalf("live folder without confirmation: got %+v", ref)
	}
	live.Confirmed = true
	if ref := domain.CheckPresenceChange(live); ref != nil {
		t.Fatalf("confirmed change must pass, got %v", ref)
	}

	claimed := base
	claimed.ClaimedBy = "other-app"
	ref = domain.CheckPresenceChange(claimed)
	if ref == nil || ref.Code != apiv3.CodeAmbiguousRepositoryMove || !strings.Contains(ref.Why, "other-app") {
		t.Fatalf("path claimed by another project: got %+v", ref)
	}
	claimed.Confirmed = true
	if ref := domain.CheckPresenceChange(claimed); ref != nil {
		t.Fatalf("confirmed claim must pass, got %v", ref)
	}

	first := base
	first.DeclaredPath = ""
	first.OtherLiveFolders = []string{"/home/a/app"}
	if ref := domain.CheckPresenceChange(first); ref != nil {
		t.Fatalf("first declaration must pass, got %v", ref)
	}
}
