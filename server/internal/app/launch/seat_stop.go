package launch

import (
	"cmp"
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) StopSeatSession(ctx context.Context, session domain.StoppingSession) error {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: session.OwnerUserID}
	reason := cmp.Or(session.Reason, "its seat left the structure of its crew")
	_, err := s.terminate(ctx, owner, session.SessionID, terminationAsk{
		reason: reason, endReason: apiv3.SessionEndStopRequested, isByOdea: true,
	})
	return err
}
