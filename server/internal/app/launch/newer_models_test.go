package launch

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

func TestLaunchAfterAdoptingANewerModel(t *testing.T) {
	repo := newerModelRepo(newerModelInstallation(10, "claude-opus-5-6", "claude-opus-5-7"))
	svc := panelProjectService(repo)
	offers := panelOf(t, svc, "").NewerModels
	if len(offers) != 1 || offers[0].Model != "claude-opus-5-7" || offers[0].Used != "claude-opus-5-6" {
		t.Fatalf("offers = %+v", offers)
	}
	o := offers[0]

	repo.levelChoices = []domain.LevelModelChoice{{Tool: o.Tool, Provider: o.Provider, LevelRank: o.Rank, ModelID: o.ChoiceID}}

	got := launchOf(t, svc, repo, domain.ExpertRank, domain.ProjectMarks{})
	if got == nil || got.Model != "claude-opus-5-7" || got.Effort != "high" {
		t.Fatalf("expert launch = %+v, want claude-opus-5-7 at high", got)
	}
	if left := panelOf(t, svc, "").NewerModels; len(left) != 0 {
		t.Fatalf("offers after adopting = %+v", left)
	}
}

// A machine without the adopted model has nothing left at that level on that
// subscription: the offer counts it before the click.
func TestLaunchOnAMachineWithoutTheAdoptedModelFallsBack(t *testing.T) {
	old := newerModelInstallation(11, "claude-opus-5-6")
	repo := newerModelRepo(newerModelInstallation(10, "claude-opus-5-6", "claude-opus-5-7"), old)
	svc := panelProjectService(repo)
	offers := panelOf(t, svc, "").NewerModels
	if len(offers) != 1 || offers[0].Machines != 1 || offers[0].MachinesTotal != 2 {
		t.Fatalf("offers = %+v, want one machine out of two", offers)
	}

	repo.levelChoices = []domain.LevelModelChoice{{Tool: "claude-code", Provider: "anthropic", LevelRank: domain.ExpertRank, ModelID: "claude-opus-5-7"}}
	repo.installations = []domain.Installation{old}

	got := launchOf(t, svc, repo, domain.ExpertRank, domain.ProjectMarks{})
	if got == nil || got.Model == "claude-opus-5-6" || got.Model == "claude-opus-5-7" {
		t.Fatalf("expert launch without the model = %+v, want another level's model", got)
	}
}

func TestKeepingTheCurrentModelHidesThatOfferOnly(t *testing.T) {
	repo := newerModelRepo(newerModelInstallation(10, "claude-opus-5-6", "claude-opus-5-7"))
	svc := panelProjectService(repo)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	offer := panelOf(t, svc, "").NewerModels[0]

	in := domain.HiddenNewerModel{Tool: offer.Tool, Provider: offer.Provider, Rank: offer.Rank, Model: offer.Model}
	if err := svc.accounts.HideNewerModel(context.Background(), operator, in); err != nil {
		t.Fatal(err)
	}

	if left := panelOf(t, svc, "").NewerModels; len(left) != 0 {
		t.Fatalf("offers after keeping = %+v", left)
	}
	in.Rank = domain.MaxRank
	if err := svc.accounts.HideNewerModel(context.Background(), operator, in); err == nil {
		t.Fatal("the max level is never offered")
	}
	repo.installations = []domain.Installation{newerModelInstallation(10, "claude-opus-5-6", "claude-opus-5-7", "claude-opus-5-8")}
	if next := panelOf(t, svc, "").NewerModels; len(next) != 1 || next[0].Model != "claude-opus-5-8" {
		t.Fatalf("offers with a later version = %+v", next)
	}
}
