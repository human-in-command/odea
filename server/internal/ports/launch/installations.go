package launch

import (
	"context"

	"odea/server/internal/domain"
)

// InstallationRepository persists machine tool installations and SemVer
// compatibility metadata.
type InstallationRepository interface {
	ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error)
}
