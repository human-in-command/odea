package projects

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) ProjectColorCatalog(ctx context.Context, actor domain.Actor) ([]domain.Repository, error) {
	if actor.Kind == domain.ActorGateway || actor.UserID <= 0 {
		return []domain.Repository{}, nil
	}
	liaison, err := s.isLiaison(ctx, actor)
	if err != nil {
		return nil, err
	}
	if liaison {
		return []domain.Repository{}, nil
	}
	return s.stores.Repositories.ListRepositories(ctx, actor.UserID, false)
}
