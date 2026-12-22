package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

type statusTx struct{}

func (statusTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (statusTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type statusReposStore struct {
	projectports.Repositories
	repo domain.Repository
}

func (s *statusReposStore) GetRepository(_ context.Context, repoID int64) (domain.Repository, error) {
	if repoID != s.repo.ID {
		return domain.Repository{}, domain.NotFound("not_found", "not found", "")
	}
	return s.repo, nil
}

func (s *statusReposStore) ListRepositories(_ context.Context, _ int64, _ bool) ([]domain.Repository, error) {
	return []domain.Repository{s.repo}, nil
}

type statusProjectsStore struct {
	projectports.Projects
	repos *statusReposStore
	calls int
}

func (s *statusProjectsStore) ListRepositorySpaces(_ context.Context, _ int64) ([]string, error) {
	return nil, nil
}

func (s *statusProjectsStore) UpdateRepositoryStatus(_ context.Context, ownerUserID, repoID int64, status domain.ProjectStatus, _ time.Time) error {
	s.calls++
	if s.repos.repo.ID == repoID && s.repos.repo.OwnerUserID == ownerUserID {
		s.repos.repo.Status = string(status)
	}
	return nil
}

type statusSheetsStore struct {
	projectports.Sheets
	versions []domain.RepositorySheetVersion
}

func (s *statusSheetsStore) ListSheetVersions(_ context.Context, _ int64) ([]domain.RepositorySheetVersion, error) {
	return s.versions, nil
}

func (s *statusSheetsStore) GetSheetVersion(_ context.Context, _ int64, version int) (domain.RepositorySheetVersion, error) {
	for _, v := range s.versions {
		if v.Version == version {
			return v, nil
		}
	}
	return domain.RepositorySheetVersion{}, domain.NotFound("not_found", "not found", "")
}

func (s *statusSheetsStore) CreateSheetVersion(_ context.Context, v domain.RepositorySheetVersion) (domain.RepositorySheetVersion, error) {
	s.versions = append([]domain.RepositorySheetVersion{v}, s.versions...)
	return v, nil
}

type statusPresenceStore struct{ projectports.Presence }

func (statusPresenceStore) ListPresencesForRepo(context.Context, int64) ([]domain.RepositoryPresence, error) {
	return nil, nil
}

type statusAlertsStore struct{ projectports.Alerts }

func (statusAlertsStore) ListOpenAlertsForRepo(context.Context, int64) ([]domain.RepositoryAlert, error) {
	return nil, nil
}

type statusAlertResStore struct{ projectports.AlertResolution }

func (statusAlertResStore) ResolveOpenAlertsForRepo(context.Context, int64, string, string, []string, time.Time) (int, error) {
	return 0, nil
}

type statusDriftsStore struct{ projectports.Drifts }

func (statusDriftsStore) ListOpenDriftsForRepo(context.Context, int64) ([]domain.RepositoryDrift, error) {
	return nil, nil
}

func (statusDriftsStore) ResolveOpenDriftsForRepo(context.Context, int64, string, string, time.Time) (int, error) {
	return 0, nil
}

type statusMarksStore struct {
	projectports.ProjectMarks
	repos *statusReposStore
}

func (s *statusMarksStore) UpdateRepositorySheetMeta(_ context.Context, repoID int64, version int, status string, _ bool, _ time.Time) error {
	if s.repos.repo.ID == repoID {
		s.repos.repo.CurrentVersion = version
		s.repos.repo.Status = status
	}
	return nil
}

func (*statusMarksStore) MarkRepository(context.Context, int64, string, string, string, time.Time) error {
	return nil
}

type statusGovStore struct{ projectports.Governance }

func (statusGovStore) GetActiveMandateForRepo(context.Context, int64) (*domain.RepositoryMandate, error) {
	return nil, nil
}

func (statusPresenceStore) ListMachinesByOwner(context.Context, int64) ([]domain.Machine, error) {
	return nil, nil
}

type statusPresenceActivityStore struct{ projectports.PresenceActivity }

func (statusPresenceActivityStore) ListOwnerMachineLiveness(context.Context, int64) (map[int64]domain.MachineLiveness, error) {
	return nil, nil
}

func (statusPresenceActivityStore) ListOwnerAgentActivity(context.Context, int64, time.Time) ([]domain.AgentActivityRow, error) {
	return nil, nil
}

func (statusPresenceActivityStore) ListOwnerAgentThreads(context.Context, int64, time.Time) ([]domain.AgentThreadRow, error) {
	return nil, nil
}

func (statusPresenceActivityStore) ListOwnerMachines(context.Context, int64) ([]domain.Machine, error) {
	return nil, nil
}

type statusLookupStore struct{ projectports.RepositoryLookups }

func (statusLookupStore) ListKeyAliasesForRepo(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (statusLookupStore) ListKeyAliasesForOwner(context.Context, int64) (map[int64][]string, error) {
	return nil, nil
}

func (statusLookupStore) ListForgeAliases(context.Context, int64) ([]domain.ForgeAlias, error) {
	return nil, nil
}

func TestSetRepositoryStatusArchivesWithoutNewSheetVersion(t *testing.T) {
	repos := &statusReposStore{
		repo: domain.Repository{
			ID:             7,
			OwnerUserID:    9,
			DisplayName:    "app",
			Status:         string(domain.ProjectStatusActive),
			CurrentVersion: 2,
		},
	}
	proj := &statusProjectsStore{repos: repos}
	sheets := &statusSheetsStore{
		versions: []domain.RepositorySheetVersion{{Version: 1}, {Version: 2}},
	}
	svc := NewService(statusTx{}, Stores{
		Repositories:      repos,
		Projects:          proj,
		Sheets:            sheets,
		Presence:          statusPresenceStore{},
		PresenceActivity:  statusPresenceActivityStore{},
		Alerts:            statusAlertsStore{},
		AlertResolution:   statusAlertResStore{},
		Drifts:            statusDriftsStore{},
		Governance:        statusGovStore{},
		RepositoryLookups: statusLookupStore{},
	}, ports.RealClock{})

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	view, err := svc.SetRepositoryStatus(context.Background(), actor, 7, "archived")
	if err != nil {
		t.Fatalf("SetRepositoryStatus(archived): %v", err)
	}
	if view.Repository.Status != string(domain.ProjectStatusArchived) {
		t.Fatalf("expected status archived, got %q", view.Repository.Status)
	}
	if view.Repository.CurrentVersion != 2 || len(view.Versions) != 2 {
		t.Fatalf("expected no new sheet version, got current_version=%d len(versions)=%d", view.Repository.CurrentVersion, len(view.Versions))
	}
	if proj.calls != 1 {
		t.Fatalf("expected 1 UpdateRepositoryStatus call, got %d", proj.calls)
	}

	view, err = svc.SetRepositoryStatus(context.Background(), actor, 7, "active")
	if err != nil {
		t.Fatalf("SetRepositoryStatus(active): %v", err)
	}
	if view.Repository.Status != string(domain.ProjectStatusActive) {
		t.Fatalf("expected status active, got %q", view.Repository.Status)
	}
}

func TestSetRepositoryStatusRejectsInvalidValue(t *testing.T) {
	repos := &statusReposStore{
		repo: domain.Repository{ID: 7, OwnerUserID: 9, Status: string(domain.ProjectStatusActive)},
	}
	proj := &statusProjectsStore{repos: repos}
	svc := NewService(statusTx{}, Stores{
		Repositories: repos,
		Projects:     proj,
	}, ports.RealClock{})

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	_, err := svc.SetRepositoryStatus(context.Background(), actor, 7, "closed")
	if err == nil {
		t.Fatal("expected error for invalid status, got nil")
	}
	var domErr *domain.Refusal
	if !errors.As(err, &domErr) || domErr.Code != apiv3.CodeInvalidField {
		t.Fatalf("expected CodeInvalidField, got %v", err)
	}
	if proj.calls != 0 {
		t.Fatalf("expected 0 UpdateRepositoryStatus calls, got %d", proj.calls)
	}
}

func TestRestoreSheetVersionPreservesArchivedStatus(t *testing.T) {
	repos := &statusReposStore{
		repo: domain.Repository{
			ID:             7,
			OwnerUserID:    9,
			DisplayName:    "app",
			Status:         string(domain.ProjectStatusActive),
			CurrentVersion: 2,
		},
	}
	proj := &statusProjectsStore{repos: repos}
	sheets := &statusSheetsStore{
		versions: []domain.RepositorySheetVersion{
			{Version: 2, Title: "App", Mission: "Build app", Status: string(domain.ProjectStatusActive)},
			{Version: 1, Title: "App", Mission: "Init app", Status: string(domain.ProjectStatusActive)},
		},
	}
	svc := NewService(statusTx{}, Stores{
		Repositories:      repos,
		Projects:          proj,
		Sheets:            sheets,
		Presence:          statusPresenceStore{},
		PresenceActivity:  statusPresenceActivityStore{},
		Alerts:            statusAlertsStore{},
		AlertResolution:   statusAlertResStore{},
		Drifts:            statusDriftsStore{},
		Governance:        statusGovStore{},
		ProjectMarks:      &statusMarksStore{repos: repos},
		RepositoryLookups: statusLookupStore{},
	}, ports.RealClock{})

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	if _, err := svc.SetRepositoryStatus(context.Background(), actor, 7, "archived"); err != nil {
		t.Fatalf("SetRepositoryStatus(archived): %v", err)
	}
	view, err := svc.RestoreVersion(context.Background(), actor, 7, 1, "restore v1")
	if err != nil {
		t.Fatalf("RestoreSheetVersion: %v", err)
	}
	if view.Repository.Status != string(domain.ProjectStatusArchived) {
		t.Fatalf("expected status to remain archived, got %q", view.Repository.Status)
	}
	if view.Versions[0].Status != string(domain.ProjectStatusArchived) {
		t.Fatalf("expected new version status to remain archived, got %q", view.Versions[0].Status)
	}
}
