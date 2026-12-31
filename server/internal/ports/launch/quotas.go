package launch

import (
	"context"

	"odea/server/internal/domain"
)

// QuotaArbitrationRepository persists quota windows and arbitration
// session/preference reads.
type QuotaArbitrationRepository interface {
	UpsertQuota(ctx context.Context, ownerUserID int64, q domain.QuotaWindow) (domain.QuotaWindow, error)
	ListQuotasByOwner(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error)
	ListOpenSessionsForArbitration(ctx context.Context, ownerUserID int64) ([]domain.ArbitrationSession, error)
	GetUserAutoSwitchOnUnavailable(ctx context.Context, userID int64) (bool, error)
}
