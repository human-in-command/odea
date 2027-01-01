package handoff

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) sessionReplaced(ctx context.Context, sessionID int64) (bool, error) {
	guard, err := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return guard.Replaced, err
}

func (s *Service) cancelIfReplaced(ctx context.Context, sessionID int64, now time.Time) (bool, error) {
	replaced, err := s.sessionReplaced(ctx, sessionID)
	if err != nil || !replaced {
		return false, err
	}
	_, err = s.stores.Handoffs.SilentlyCancelPendingHandoffNotes(ctx, sessionID, domain.HandoffAbandonOther, domain.ReplacedHandoffReason, now)
	return true, err
}
