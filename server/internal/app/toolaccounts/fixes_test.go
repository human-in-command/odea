package toolaccounts

import (
	"testing"

	"odea/server/internal/domain"
)

func TestMergeConfirmedRepositoryFolders(t *testing.T) {
	sessionFolders := []string{"/home/dev/projects/app-a", "/home/dev/projects/infra/forge-local"}
	choices := []domain.InventoryChoice{
		{Kind: "repository", Key: "/home/dev/projects/infra/forge-local", State: "confirmed"},
		{Kind: "repository", Key: "/home/dev/projects/infra/new-repo", State: "confirmed"},
		{Kind: "repository", Key: "/home/dev/projects/infra/ignored", State: "excluded"},
		{Kind: "root", Key: "/home/dev", State: "confirmed"},
	}
	got := mergeConfirmedRepositoryFolders(sessionFolders, choices)
	want := []string{
		"/home/dev/projects/app-a",
		"/home/dev/projects/infra/forge-local",
		"/home/dev/projects/infra/new-repo",
	}
	if len(got) != len(want) {
		t.Fatalf("mergeConfirmedRepositoryFolders len = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mergeConfirmedRepositoryFolders[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
