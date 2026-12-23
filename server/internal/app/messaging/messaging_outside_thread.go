package messaging

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// RefuseOutsideThread returns the refusal of a session that is not in th.
// notFound is what the caller answers for a missing thread.
func (s *Service) RefuseOutsideThread(ctx context.Context, actor domain.Actor, th domain.Thread, notFound *domain.Refusal) (*domain.Refusal, error) {
	admitted, err := s.sessionThreadAdmitted(ctx, actor, th)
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
	}, notFound), nil
}

// outsideThreadError is RefuseOutsideThread as one error, for callers that
// refuse right away.
func (s *Service) outsideThreadError(ctx context.Context, actor domain.Actor, th domain.Thread) error {
	ref, err := s.RefuseOutsideThread(ctx, actor, th, threadNotFound(th.ID))
	if err != nil {
		return err
	}
	return ref
}

// threadNotFound is the answer for a thread the caller cannot reach.
func threadNotFound(threadID int64) *domain.Refusal {
	return domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Thread %d was not found.", threadID),
		"Verify the thread ID and retry.",
	)
}
