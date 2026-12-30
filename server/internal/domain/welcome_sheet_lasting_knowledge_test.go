package domain

import (
	"slices"
	"testing"
)

func TestRenderWelcomeRepositoryLastingKnowledge(t *testing.T) {
	t.Parallel()
	repo := WelcomeRepository{DisplayName: "app", CurrentVersion: 1, Mission: "Build app"}
	without := renderWelcomeRepository(&repo, false)
	if want := []string{"Your repository (app): Build app."}; !slices.Equal(without, want) {
		t.Fatalf("without = %q, want %q", without, want)
	}
	repo.LastingKnowledge = "Decisions: docs/decisions."
	want := []string{without[0], "  Lasting decisions and tasks go: Decisions: docs/decisions."}
	if got := renderWelcomeRepository(&repo, false); !slices.Equal(got, want) {
		t.Fatalf("with = %q, want %q", got, want)
	}
}
