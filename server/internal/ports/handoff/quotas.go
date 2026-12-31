package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type QuotaRepository interface {
	ListQuotasByOwner(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error)
}
