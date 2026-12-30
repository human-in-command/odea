package projects

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type ProjectColorChange struct {
	ProjectID   int64
	DisplayName string
	OwnerUserID int64
	ColorKey    string
	Color       apiv3.ProjectColorName
	Slot        int
	AlsoWornBy  []string
}

func (s *Service) SetProjectColor(ctx context.Context, actor domain.Actor, repoID int64, name apiv3.ProjectColorName) (ProjectColorChange, error) {
	none := ProjectColorChange{}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return none, err
	}
	repo, err = s.resolveActiveRepository(ctx, repo)
	if err != nil {
		return none, err
	}
	launchID, err := s.launchProjectID(ctx, actor)
	if err != nil {
		return none, err
	}
	if ref := domain.ProjectColorRight(launchID, repo.ID, repo.DisplayName); ref != nil {
		return none, ref
	}
	slot, ref := domain.ProjectColorSlot(name)
	if ref != nil {
		return none, ref
	}
	key := domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: repo.DisplayName, CanonicalKey: repo.CanonicalKey})
	change := ProjectColorChange{
		ProjectID: repo.ID, DisplayName: repo.DisplayName, OwnerUserID: repo.OwnerUserID,
		ColorKey: key, Color: name, Slot: slot,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		projects, err := s.stores.Repositories.ListRepositories(txCtx, repo.OwnerUserID, false)
		if err != nil {
			return fmt.Errorf("list projects of owner %d: %w", repo.OwnerUserID, err)
		}
		registered, err := s.stores.Colors.ListProjectColors(txCtx, repo.OwnerUserID)
		if err != nil {
			return err
		}
		change.AlsoWornBy = domain.ProjectsWearingColor(slot, repo.ID, projects, registered)
		return s.stores.Colors.SetRepoColorSlot(txCtx, repo.OwnerUserID, key, slot, actor.Handle()+"#"+actor.SessionCode, s.clock.Now().UTC())
	})
	if err != nil {
		return none, err
	}
	return change, nil
}

func (s *Service) launchProjectID(ctx context.Context, actor domain.Actor) (int64, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return 0, nil
	}
	declared, err := s.stores.Projects.GetSessionRepoContext(ctx, actor.SessionID)
	if err != nil {
		return 0, fmt.Errorf("get session repo context: %w", err)
	}
	if declared.RepositoryID == nil {
		return 0, nil
	}
	linked, err := s.stores.Repositories.GetRepository(ctx, *declared.RepositoryID)
	if err == nil {
		linked, err = s.resolveActiveRepository(ctx, linked)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, domain.Unavailable(err)
	}
	return linked.ID, nil
}
func (s *Service) Now() time.Time { return s.clock.Now().UTC() }
