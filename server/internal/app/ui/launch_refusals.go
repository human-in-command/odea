package ui

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) MarkLaunchRefusalSeen(ctx context.Context, actor domain.Actor, refusalID int64) (domain.LaunchRefusal, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return domain.LaunchRefusal{}, err
	}
	if s.stores.LaunchRefusals == nil {
		return domain.LaunchRefusal{}, domain.NotFound(
			apiv3.CodeNotFound,
			"Launch refusal not found.",
			"Verify the launch refusal ID.",
		)
	}
	seen, err := s.stores.LaunchRefusals.MarkLaunchRefusalSeen(ctx, userID, refusalID, s.clock.Now().UTC())
	if errors.Is(err, domain.ErrNotFound) {
		return domain.LaunchRefusal{}, domain.NotFound(
			apiv3.CodeNotFound,
			"Launch refusal not found.",
			"Verify the launch refusal ID.",
		)
	}
	if err != nil {
		return domain.LaunchRefusal{}, err
	}
	return seen, nil
}
