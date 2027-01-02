package structures

import (
	"context"

	"odea/server/internal/domain"
)

type OwnerAvailableLevelsReader interface {
	AvailableCognitiveLevels(ctx context.Context, ownerUserID int64) (map[domain.CognitiveLevel]bool, error)
}
