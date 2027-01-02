package structures

import (
	"context"

	"odea/server/internal/domain"
)

type AgreementWaitRepository interface {
	ListAgreementWaits(ctx context.Context, crewID int64) ([]domain.AgreementWait, error)
	SaveAgreementWait(ctx context.Context, wait domain.AgreementWait) error
	ListSeatPauses(ctx context.Context, crewID int64) (map[int64]domain.OwnerPause, error)
}
