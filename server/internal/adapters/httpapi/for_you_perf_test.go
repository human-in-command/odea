package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	projectsapp "odea/server/internal/app/projects"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
	sessionports "odea/server/internal/ports/session"
	uiports "odea/server/internal/ports/ui"
)

type countingDeclaredModelsSessionRepo struct {
	sessionports.Lifecycle
	sessionports.Queries
	sessionports.AgentNewsRepository
	sessionports.WelcomeRepository
	sessionports.ConnectorSessionMetaRepository
	sessionports.SessionUsageBatchRepository
	calls      int
	machineIDs []int64
	rows       []sessionports.MachineDeclaredModelsRow
}

func (r *countingDeclaredModelsSessionRepo) ListInstallationsDeclaredModels(_ context.Context, machineIDs []int64) ([]sessionports.MachineDeclaredModelsRow, error) {
	r.calls++
	r.machineIDs = append([]int64(nil), machineIDs...)
	return r.rows, nil
}

type stubForYouPerfUIRepo struct {
	uiports.ViewsRepository
	uiports.UIForYouSectionsRepository
	uiports.UIForYouThreadsRepository
	uiports.UITeamVisibilityRepository
	compactions     []uiports.UIForYouCompactionRow
	contextSessions []uiports.UIForYouContextSessionRow
	joinRequests    []uiports.UIForYouJoinRequestRow
	availCalls      int
	availTeams      []int64
	availByTeam     map[int64]map[int64]string
	projectAlerts   []uiports.UIProjectAlert
}

func (r *stubForYouPerfUIRepo) ListForYouProjectAlerts(context.Context, int64) ([]uiports.UIProjectAlert, error) {
	return r.projectAlerts, nil
}

func (r *stubForYouPerfUIRepo) ListForYouCompactions(context.Context, int64) ([]uiports.UIForYouCompactionRow, error) {
	return r.compactions, nil
}
func (r *stubForYouPerfUIRepo) ListForYouContextSessions(context.Context, int64) ([]uiports.UIForYouContextSessionRow, error) {
	return r.contextSessions, nil
}
func (r *stubForYouPerfUIRepo) ListForYouJoinRequests(context.Context, int64, time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
	return r.joinRequests, nil
}
func (r *stubForYouPerfUIRepo) ListAgentAvailabilityRefsByTeams(_ context.Context, teamIDs []int64, _ []int64, _ time.Time) map[int64]map[int64]string {
	r.availCalls++
	r.availTeams = append([]int64(nil), teamIDs...)
	return r.availByTeam
}

type stubForYouPerfProjectsRepo struct {
	projectports.ViewLookups
	projectports.RepositoryLookups
	alerts     []projectports.ForYouOpenAlertRow
	alertsErr  error
	keysCalled bool
}

func (r *stubForYouPerfProjectsRepo) ListDisputedRepositories(context.Context, int64) ([]domain.Repository, error) {
	return nil, nil
}
func (r *stubForYouPerfProjectsRepo) ListForYouOpenAlerts(context.Context, int64) ([]projectports.ForYouOpenAlertRow, error) {
	if r.alertsErr != nil {
		return nil, r.alertsErr
	}
	return r.alerts, nil
}
func (r *stubForYouPerfProjectsRepo) ListRepositoryKeysByIDs(context.Context, []int64) (map[int64]string, error) {
	r.keysCalled = true
	return map[int64]string{}, nil
}

func TestForYouSessionCardsDeduplicatesDeclaredModels(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ctxUsed := 50_000
	ctxMax := 100_000
	model := "claude-sonnet-4"

	uiRepo := &stubForYouPerfUIRepo{
		compactions: []uiports.UIForYouCompactionRow{
			{
				ActionID: 1, SessionID: 10, ActionType: "compact", ActionState: domain.ActionStateRequested,
				SessionCode: "cmp01", Handle: "c@box1", RequestedAt: now,
				Measure: uiports.UIForYouSessionMeasure{MachineID: 101, AgentType: "claude-code", Model: &model, LastSeenAt: now, ContextUsed: &ctxUsed, ContextMax: &ctxMax},
			},
		},
		contextSessions: []uiports.UIForYouContextSessionRow{
			{
				SessionID: 10, SessionCode: "cmp01", Handle: "c@box1", ContextUsed: ctxUsed,
				Measure: uiports.UIForYouSessionMeasure{MachineID: 101, AgentType: "claude-code", Model: &model, LastSeenAt: now, ContextUsed: &ctxUsed, ContextMax: &ctxMax},
			},
			{
				SessionID: 20, SessionCode: "ctx02", Handle: "g@box2", ContextUsed: ctxUsed,
				Measure: uiports.UIForYouSessionMeasure{MachineID: 102, AgentType: "gemini", Model: &model, LastSeenAt: now, ContextUsed: &ctxUsed, ContextMax: &ctxMax},
			},
		},
	}
	sessRepo := &countingDeclaredModelsSessionRepo{}
	rt := &Router{deps: Dependencies{
		Clock: clk,
		UI: uiapp.NewService(uiapp.Stores{
			Views:          uiRepo,
			ForYouSections: uiRepo,
			ForYouThreads:  uiRepo,
			TeamVisibility: uiRepo,
		}, clk, "test"),
		Sessions: newTestSessionService(nil, sessRepo, nil, clk, "test"),
	}}

	compactions, ctxSessions := rt.ui().ForYouSessionCards(context.Background(), 7, now)
	if sessRepo.calls != 1 {
		t.Fatalf("expected 1 ListInstallationsDeclaredModels call, got %d", sessRepo.calls)
	}
	if len(sessRepo.machineIDs) != 2 || sessRepo.machineIDs[0] != 101 || sessRepo.machineIDs[1] != 102 {
		t.Fatalf("expected union machine IDs [101 102], got %v", sessRepo.machineIDs)
	}
	if len(compactions) != 1 || len(ctxSessions) != 2 {
		t.Fatalf("unexpected cards: compactions=%d ctxSessions=%d", len(compactions), len(ctxSessions))
	}
	if ctxSessions[0].CompactionRequested == nil && ctxSessions[1].CompactionRequested == nil {
		t.Fatalf("expected compaction_requested to link to session 10")
	}
}

func TestForYouJoinRequestsBatchesAvailabilityByTeams(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	otherOwner := int64(99)
	team1, team2 := int64(11), int64(12)

	uiRepo := &stubForYouPerfUIRepo{
		joinRequests: []uiports.UIForYouJoinRequestRow{
			{ID: 1, ThreadID: 501, Subject: "T1", TeamID: &team1, AgentID: 301, AgentName: "a1", AgentType: "claude-code", MachineName: "m1", OwnerUserID: &otherOwner, OwnerName: "Bob", CreatedAt: now},
			{ID: 2, ThreadID: 502, Subject: "T2", TeamID: &team2, AgentID: 302, AgentName: "a2", AgentType: "gemini", MachineName: "m2", OwnerUserID: &otherOwner, OwnerName: "Bob", CreatedAt: now},
			{ID: 3, ThreadID: 503, Subject: "T3", TeamID: &team1, AgentID: 303, AgentName: "a3", AgentType: "codex", MachineName: "m3", OwnerUserID: &otherOwner, OwnerName: "Bob", CreatedAt: now},
		},
		availByTeam: map[int64]map[int64]string{
			team1: {301: "dispo:701"},
			team2: {302: "dispo:702"},
		},
	}
	rt := &Router{deps: Dependencies{
		Clock: clk,
		UI: uiapp.NewService(uiapp.Stores{
			Views:          uiRepo,
			ForYouSections: uiRepo,
			ForYouThreads:  uiRepo,
			TeamVisibility: uiRepo,
		}, clk, "test"),
	}}

	out := rt.ui().LoadForYouJoinRequests(context.Background(), 7, now)
	if uiRepo.availCalls != 1 {
		t.Fatalf("expected 1 batched ListAgentAvailabilityRefsByTeams call, got %d", uiRepo.availCalls)
	}
	if len(out) != 3 || out[0].Ref != "dispo:701" || out[1].Ref != "dispo:702" || out[2].Ref != "agent:303" {
		t.Fatalf("unexpected join request refs: %+v", out)
	}
}

func TestLoadForYouProjectAlertsUsesServiceRepositoryKey(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	projRepo := &stubForYouPerfProjectsRepo{
		alerts: []projectports.ForYouOpenAlertRow{
			{
				Alert:         domain.RepositoryAlert{ID: 5, RepositoryID: 44, Kind: "dispute_unanswered", CreatedAt: now},
				RepositoryKey: "git.example.test/org/repo44",
				DisplayName:   "Repo 44",
			},
		},
	}
	rt := &Router{deps: Dependencies{
		Clock:    clk,
		Projects: projectsapp.NewService(nil, projectsapp.Stores{ViewLookups: projRepo, RepositoryLookups: projRepo}, clk),
	}}

	got := rt.ui().LoadForYouProjectAlerts(context.Background(), domain.Actor{UserID: 7}, uiports.UIForYouData{}, now)
	if projRepo.keysCalled {
		t.Fatal("ListRepositoryKeysByIDs must not be called when ForYouAlerts provides RepositoryKey")
	}
	if len(got) != 1 || got[0].RepositoryKey != "git.example.test/org/repo44" || got[0].DisplayName != "Repo 44" {
		t.Fatalf("unexpected project alerts: %+v", got)
	}
}

func TestLoadForYouProjectAlertsFallsBackToUIAlertsOnServiceError(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	projRepo := &stubForYouPerfProjectsRepo{alertsErr: errors.New("transient")}
	uiRepo := &stubForYouPerfUIRepo{projectAlerts: []uiports.UIProjectAlert{
		{ID: 5, RepositoryID: 44, RepositoryKey: "git.example.test/org/repo44", RepositoryName: "Repo 44", Kind: "dispute_unanswered", CreatedAt: now},
	}}
	rt := &Router{deps: Dependencies{
		Clock: clk,
		UI: uiapp.NewService(uiapp.Stores{
			Views:          uiRepo,
			ForYouSections: uiRepo,
			ForYouThreads:  uiRepo,
			TeamVisibility: uiRepo,
		}, clk, "test"),
		Projects: projectsapp.NewService(nil, projectsapp.Stores{ViewLookups: projRepo, RepositoryLookups: projRepo}, clk),
	}}

	// The dashboard data was loaded without alerts (GetForYouWithoutAlerts).
	got := rt.ui().LoadForYouProjectAlerts(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7}, uiports.UIForYouData{}, now)
	if len(got) != 1 || got[0].RepositoryKey != "git.example.test/org/repo44" {
		t.Fatalf("expected the UI alerts as fallback, got %+v", got)
	}
}

func (r *stubForYouPerfProjectsRepo) ListRepositoryAlertDiffs(context.Context, []int64) (map[int64][]byte, error) {
	return map[int64][]byte{}, nil
}

func newTestProjectsService(tx ports.TxManager, repo *postgres.ProjectsRepo, clk ports.Clock) *projectsapp.Service {
	return projectsapp.NewService(tx, projectsapp.Stores{
		Projects:          repo,
		ProjectMarks:      repo,
		Repositories:      repo,
		RepositoryLookups: repo,
		RepositoryKeys:    repo,
		Sheets:            repo,
		ThreadSheets:      repo,
		Presence:          repo,
		PresenceActivity:  repo,
		Drifts:            repo,
		Alerts:            repo,
		AlertResolution:   repo,
		Governance:        repo,
		Services:          repo,
		ServiceAudiences:  repo,
		Spaces:            repo,
		SpaceMutations:    repo,
		Views:             repo,
		ViewLookups:       repo,
	}, clk)
}
