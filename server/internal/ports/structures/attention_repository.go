package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AttentionRepository interface {
	ReadAttentionFacts(ctx context.Context, ownerUserID, crewID int64, since time.Time) (domain.AttentionFacts, error)
}
