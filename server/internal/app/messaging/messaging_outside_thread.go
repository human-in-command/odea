package messaging

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// notFound is what the caller answers for a missing thread.
func (s *Service) RefuseOutsideThread(ctx context.Context, actor domain.Actor, th domain.Thread, notFound *domain.Refusal) (*domain.Refusal, error) {
	admitted, err := s.sessionThreadAdmitted(ctx, actor, th)
	if err != nil {
		return nil, err
	}
	letsIn, err := s.planLetsIn(ctx, actor, th.ID)
	if err != nil {
		return nil, err
	}
	return domain.RefuseNotParticipant(domain.OutsideThread{
		ID:             th.ID,
		State:          th.State,
		Scope:          th.Scope,
		Access:         th.Access,
		TeamVisibility: th.TeamVisibility,
		Admitted:       admitted,
		IsAuthorless:   th.CreatedBy == 0,
		LetsIn:         letsIn,
	}, notFound), nil
}

func (s *Service) outsideThreadError(ctx context.Context, actor domain.Actor, th domain.Thread) error {
	ref, err := s.RefuseOutsideThread(ctx, actor, th, threadNotFound(th.ID))
	if err != nil {
		return err
	}
	return ref
}

func threadNotFound(threadID int64) *domain.Refusal {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Thread %d was not found.", threadID),
		"Verify the thread ID and retry.",
	)
}
