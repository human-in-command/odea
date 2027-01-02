package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ReinforcementIdleRepository interface {
	ListReinforcementIdleCandidates(ctx context.Context, crewID int64, askedBefore time.Time) ([]domain.ReinforcementIdleCandidate, error)
	SetReinforcementIdleSince(ctx context.Context, actionID int64, idleSince *time.Time) error
}
