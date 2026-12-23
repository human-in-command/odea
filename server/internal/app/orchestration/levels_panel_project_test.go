package orchestration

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

// panelProjectInstallations lists the machine's installations as the owner's.
type panelProjectInstallations struct{ *lot1aOrchRepo }

func (r panelProjectInstallations) ListInstallationsByOwner(context.Context, int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func panelProjectService(repo *lot1aOrchRepo) *Service {
	stores := lot1aStores(repo)
	stores.Installations = panelProjectInstallations{repo}
	return NewService(stubTxManager{}, stores, &lot1aMachineRepo{machines: map[string]domain.Machine{}},
		&lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{}}, nil, &recordingEventBus{}, &stubClock{now: panelProjectNow})
}

// A supervised subscription of unknown retention, and a ZDR one.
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

// launchOf is the model a launch naming a level and no tool takes in a project with
// these marks, nil when it takes none.
func launchOf(t *testing.T, svc *Service, repo *lot1aOrchRepo, rank int, marks domain.ProjectMarks) *LevelsPanelChoice {
	t.Helper()
	usable := domain.InstallationsForProject(repo.installations, repo.toolAccounts, marks)
	snap := launchMachineSnapshot{
		installations: repo.installations, available: repo.installations,
		unsuspended: repo.installations, ownerAccounts: repo.toolAccounts,
	}
	_, sel, err := svc.launchArbitrateUnsetToolModel(context.Background(), domain.ActorOperator, LaunchSessionInput{}, launchRefusalContext{},
		"devbox", 1, marks, snap, usable, rank, launchSelection{}, nil)
	if err != nil {
		if asRefusal(err) == nil {
			t.Fatal(err)
		}
		return nil
	}
	if sel.model == "" {
		return nil
	}
	return &LevelsPanelChoice{Tool: sel.tool, Model: sel.model, Effort: sel.effort}
}

func TestLevelsPanelForAProjectGivesWhatALaunchThereGets(t *testing.T) {
	picks := map[domain.ProjectKind]string{}
	for _, kind := range panelProjectKinds {
		repo := panelProjectRepo(10, panelProjectAccounts()...)
		svc := panelProjectService(repo)
		view := panelOf(t, svc, kind)
		for i, rank := range domain.AllLevelRanks {
			want := launchOf(t, svc, repo, rank, kind.Marks())
			var got *LevelsPanelChoice
			if c := view.Levels[i].Chosen; c != nil {
				got = &LevelsPanelChoice{Tool: c.Tool, Model: c.Model, Effort: c.Effort}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s rank %d: panel says %+v, a launch gets %+v", kind, rank, got, want)
			}
			if rank == domain.StandardRank && got != nil {
				picks[kind] = view.Levels[i].Chosen.Provider
				if view.NextLaunch == nil || view.NextLaunch.Provider != view.Levels[i].Chosen.Provider {
					t.Errorf("%s: next launch = %+v, want %s", kind, view.NextLaunch, view.Levels[i].Chosen.Provider)
				}
			}
		}
	}
	for _, kind := range []domain.ProjectKind{domain.ProjectKindNoSupervised, domain.ProjectKindClientZDR} {
		if picks[kind] != "openai" {
			t.Errorf("%s: standard goes to %q, want the subscription the project accepts", kind, picks[kind])
		}
	}
}

func TestLevelsPanelForAProjectSaysWhyASubscriptionIsOut(t *testing.T) {
	svc := panelProjectService(panelProjectRepo(10, panelProjectAccounts()...))
	for kind, reason := range map[domain.ProjectKind]string{
		domain.ProjectKindClientZDR:    "zdr_excluded",
		domain.ProjectKindNoSupervised: "supervised",
	} {
		seen := 0
		for _, level := range panelOf(t, svc, kind).Levels {
			for _, c := range level.Candidates {
				if c.Provider == "anthropic" {
					seen++
					if c.Eligible || c.Reason != reason {
						t.Errorf("%s: candidate %s reason = %q, want %q", kind, c.ModelID, c.Reason, reason)
					}
				}
			}
		}
		if seen == 0 {
			t.Errorf("%s: no candidate of the excluded subscription is listed", kind)
		}
	}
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

func TestLevelsPanelForAProjectThatNothingCanServe(t *testing.T) {
	unmarked := panelProjectAccounts()[:1]
	spent := panelProjectAccounts()[1:]
	for name, c := range map[string]struct {
		used     float64
		accounts []domain.ToolAccount
	}{
		"no ZDR subscription":            {used: 10, accounts: unmarked},
		"ZDR subscription out of credit": {used: 100, accounts: spent},
	} {
		repo := panelProjectRepo(c.used, c.accounts...)
		svc := panelProjectService(repo)
		view := panelOf(t, svc, domain.ProjectKindClientZDR)
		if view.NextLaunch != nil {
			t.Errorf("%s: next launch = %+v, want none", name, view.NextLaunch)
		}
		for i, rank := range domain.AllLevelRanks {
			level := view.Levels[i]
			if level.Chosen != nil || level.Reason != "" {
				t.Errorf("%s rank %d: chosen %+v (%q), want nothing", name, rank, level.Chosen, level.Reason)
			}
			if launch := launchOf(t, svc, repo, rank, domain.ProjectKindClientZDR.Marks()); launch != nil {
				t.Errorf("%s rank %d: a launch gets %+v, want a refusal", name, rank, launch)
			}
			if rank == domain.StandardRank && len(level.Candidates) == 0 {
				t.Errorf("%s: no candidate to give the reasons", name)
			}
			for _, cand := range level.Candidates {
				if cand.Selected || cand.Reason == "" {
					t.Errorf("%s rank %d: candidate = %+v, want a reason it is not picked", name, rank, cand)
				}
			}
		}
	}
}
