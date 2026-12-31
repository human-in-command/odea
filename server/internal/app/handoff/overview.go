package handoff

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) ListUIHandoffs(ctx context.Context, actor domain.Actor, includeSeen bool, limit int) ([]domain.Handoff, error) {
	if actor.Kind != domain.ActorOperator {
		return nil, domain.Forbidden(
			apiv3.CodeUIOnly,
			"Handoff overview is reserved for human operators.",
			"Authenticate through the web interface.",
		)
	}
	return s.stores.HandoffCore.ListHandoffsByOwner(ctx, actor.UserID, includeSeen, limit)
}

func (s *Service) MarkHandoffSeen(ctx context.Context, actor domain.Actor, handoffID int64) (domain.Handoff, error) {
	if actor.Kind != domain.ActorOperator {
		return domain.Handoff{}, domain.Forbidden(
			apiv3.CodeUIOnly,
			"Marking handoffs seen is reserved for human operators.",
			"Authenticate through the web interface.",
		)
	}
	h, err := s.stores.HandoffCore.MarkHandoffSeen(ctx, handoffID, actor.UserID, s.clock.Now().UTC())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Handoff{}, domain.NotFound(
				apiv3.CodeNoHandoff,
				fmt.Sprintf("Handoff %d was not found.", handoffID),
				"Verify the handoff identifier.",
			)
		}
		return domain.Handoff{}, err
	}
	return h, nil
}

// HandoffLevelFallback returns the level fallback of a handoff, nil when its
// successor gets the level asked for.
func HandoffLevelFallback(h domain.Handoff) *domain.LevelFallback {
	return shared.StoredLevelFallback(shared.ReadStoredObject(h.Parameters))
}
