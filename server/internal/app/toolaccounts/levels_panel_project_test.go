package toolaccounts

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

var panelProjectNow = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

var panelProjectKinds = []domain.ProjectKind{
	domain.ProjectKindOpen, domain.ProjectKindNoSupervised, domain.ProjectKindClientZDR,
}

func panelProjectRepo(used float64, accounts ...domain.ToolAccount) *lot1aOrchRepo {
	repo := &lot1aOrchRepo{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, Tool: "claude-code"},
			{ID: 2, MachineID: 10, Tool: "codex"},
		},
		toolAccounts: accounts,
	}
	for _, acc := range accounts {
		repo.quotas = append(repo.quotas, levelsPanelWindow(acc.ID, "", "week", used, panelProjectNow, 72*time.Hour))
	}
	return repo
}

type panelProjectInstallations struct{ *lot1aOrchRepo }

func (r panelProjectInstallations) ListInstallationsByOwner(context.Context, int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func panelProjectService(repo *lot1aOrchRepo) *Service {
	stores := lot1aStores(repo)
	stores.Installations = panelProjectInstallations{repo}
	return NewService(stubTxManager{}, stores, &lot1aMachineRepo{machines: map[string]domain.Machine{}},
		&lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{}}, &recordingEventBus{}, &stubClock{now: panelProjectNow})
}

func panelProjectAccounts() []domain.ToolAccount {
	return []domain.ToolAccount{
		{ID: 1, OwnerUserID: 1, Provider: "anthropic", Supervised: true},
		{ID: 2, OwnerUserID: 1, Provider: "openai", ZDR: domain.ZDRMarkYes},
	}
}

func panelOf(t *testing.T, svc *Service, kind domain.ProjectKind) LevelsPanelView {
	t.Helper()
	view, err := svc.GetLevelsPanel(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, kind)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestLevelsPanelWithoutProjectMarksIsTheLaunchWithoutAProject(t *testing.T) {
	repo := panelProjectRepo(10, panelProjectAccounts()...)
	svc := panelProjectService(repo)
	view := panelOf(t, svc, "")
	board, err := svc.loadArbitrationBoard(context.Background(), 1, repo.installations, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, rank := range domain.AllLevelRanks {
		if want := board.usualBoard(rank).panelLevel(rank); !reflect.DeepEqual(view.Levels[i], want) {
			t.Errorf("rank %d: %+v, want %+v", rank, view.Levels[i], want)
		}
	}
}
