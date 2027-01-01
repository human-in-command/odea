package launch

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) StopSeatSession(ctx context.Context, session domain.StoppingSession) error {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: session.OwnerUserID}
	_, err := s.TerminateSession(ctx, owner, session.SessionID, "its seat left the structure of its crew")
	return err
}
