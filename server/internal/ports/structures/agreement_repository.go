package structures

import (
	"context"

	"odea/server/internal/domain"
)

type AgreementRepository interface {
	KeepAgreement(ctx context.Context, agreement domain.CrewAgreement) (int64, error)
	FindAgreement(ctx context.Context, agreementID int64) (domain.CrewAgreement, error)
	LockAgreement(ctx context.Context, agreementID int64) (domain.CrewAgreement, error)
	SettleAgreement(ctx context.Context, agreement domain.CrewAgreement) error
	ListPendingAgreements(ctx context.Context, crewID int64) ([]domain.CrewAgreement, error)
	ListPendingOwnerAgreements(ctx context.Context, ownerUserID int64) ([]domain.CrewAgreement, error)
}
