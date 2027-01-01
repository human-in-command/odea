package handoff

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
)

const replacedAbandonReason = "another session took over its work"

func (s *Service) sessionReplaced(ctx context.Context, sessionID int64) (bool, error) {
	guard, err := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return guard.Replaced, err
}

func (s *Service) abandonIfReplaced(ctx context.Context, sessionID, handoffID int64, now time.Time) (bool, error) {
	replaced, err := s.sessionReplaced(ctx, sessionID)
	if err != nil || !replaced {
		return false, err
	}
	_, err = s.stores.Handoffs.AbandonHandoff(ctx, handoffID, domain.HandoffAbandonOther, replacedAbandonReason, now)
	return true, err
}

func (s *Service) SignalReplacedSessionInTx(txCtx context.Context, old domain.SessionDetail, line string, now time.Time) error {
	sessionID := old.ID
	_, err := s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, old.AgentID, &sessionID, domain.BreadcrumbKindSignal, line, now)
	return err
}
