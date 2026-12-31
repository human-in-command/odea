package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ManagedCredentialRepository interface {
	FindToolAccountCredential(ctx context.Context, ownerUserID, accountID int64) (domain.LeasableCredential, error)
	RecordCredentialState(ctx context.Context, accountID int64, fingerprint string, state domain.CredentialState) error
	LastCredentialProbeAt(ctx context.Context, accountID int64) (*time.Time, error)
	ListMachinesLastSeen(ctx context.Context, ownerUserID int64) ([]domain.MachineLastSeen, error)
	StoreManagedAccountModels(ctx context.Context, installationID, accountID int64, models []byte, measuredAt time.Time) error
}
