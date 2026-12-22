package orchestration

import (
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

// Without a click, a launch takes what it took before newer models were offered
// (#1742). This file uses nothing that change added, so it runs on the code before it.
func TestLaunchWithANewerModelDeclaredAndNoChoiceIsUnchanged(t *testing.T) {
	repo := newerModelRepo(newerModelInstallation(10, "claude-opus-5-6", "claude-opus-5-7"))
	svc := panelProjectService(repo)

	got := map[int]string{}
	for _, rank := range domain.AllLevelRanks {
		if c := launchOf(t, svc, repo, rank, domain.ProjectMarks{}); c != nil {
			got[rank] = c.Model + " " + c.Effort
		}
	}

	want := map[int]string{
		domain.StandardRank: "claude-haiku-5-5 high",
		domain.ExpertRank:   "claude-opus-5-6 high",
		domain.BasicRank:    "claude-haiku-5-5 low",
		domain.AdvancedRank: "claude-sonnet-5-6 medium",
		domain.MaxRank:      "claude-fable-5-2 ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("launches = %v, want %v", got, want)
	}
}

func newerModelInstallation(machine int64, opus ...string) domain.Installation {
	models := `"claude-haiku-5-5","claude-sonnet-5-6","claude-fable-5-2"`
	for _, id := range opus {
		models += `,"` + id + `"`
	}
	return domain.Installation{
		ID: machine, MachineID: machine, Tool: "claude-code",
		Capabilities: []byte(`{"models":[` + models + `]}`),
	}
}

func newerModelRepo(installations ...domain.Installation) *lot1aOrchRepo {
	repo := panelProjectRepo(10, domain.ToolAccount{ID: 1, OwnerUserID: 1, Provider: "anthropic"})
	repo.installations = installations
	return repo
}
