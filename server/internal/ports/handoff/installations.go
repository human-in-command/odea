package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type InstallationRepository interface {
	ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error)
	FindInstallationByMachineAndTool(ctx context.Context, machineID int64, tool string) (domain.Installation, error)
}
