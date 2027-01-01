package launch

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) StopSeatSession(ctx context.Context, session domain.StoppingSession) error {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: session.OwnerUserID}
	_, err := s.terminate(ctx, owner, session.SessionID, terminationAsk{
		reason: "its seat left the structure of its crew", endReason: apiv3.SessionEndStopRequested, isByOdea: true,
	})
	return err
}
