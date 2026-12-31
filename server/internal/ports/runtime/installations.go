package runtime

import (
	"context"

	"odea/server/internal/domain"
)

type InstallationRepository interface {
	ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error)
}
