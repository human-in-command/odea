package projects

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
)

type colorCatalogRepos struct {
	projectports.Repositories
	repos []domain.Repository
}

func (s *colorCatalogRepos) ListRepositories(_ context.Context, owner int64, _ bool) ([]domain.Repository, error) {
	out := []domain.Repository{}
	for _, r := range s.repos {
		if r.OwnerUserID == owner {
			out = append(out, r)
		}
	}
	return out, nil
}

func TestProjectColorCatalogListsOnlyTheActorsProjectsArchivedIncluded(t *testing.T) {
	repos := &colorCatalogRepos{repos: []domain.Repository{
		{ID: 1, OwnerUserID: 9, CanonicalKey: "perso/lien", DisplayName: "lien", Status: string(domain.ProjectStatusActive)},
		{ID: 2, OwnerUserID: 9, CanonicalKey: "perso/old", DisplayName: "old", Status: string(domain.ProjectStatusArchived)},
		{ID: 3, OwnerUserID: 4, CanonicalKey: "other/secret", DisplayName: "secret", Status: string(domain.ProjectStatusActive)},
	}}
	svc := NewService(statusTx{}, Stores{Repositories: repos}, ports.RealClock{})

	got, err := svc.ProjectColorCatalog(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 9})
	if err != nil {
		t.Fatalf("ProjectColorCatalog: %v", err)
	}
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("catalog for owner 9 = %+v, want its active and archived projects only", got)
	}

	got, err = svc.ProjectColorCatalog(context.Background(), domain.Actor{Kind: domain.ActorGateway, UserID: 9})
	if err != nil || len(got) != 0 {
		t.Fatalf("gateway catalog = %+v err=%v, want empty", got, err)
	}
}
