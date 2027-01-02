package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ActiveMajors interface {
	GetActiveMajorTarget(ctx context.Context, machineID, ownerUserID int64, tool string) (ActiveMajorTarget, error)
	SetInstallationActiveMajor(
		ctx context.Context,
		installationID int64,
		machineID int64,
		tool string,
		chosen domain.InstalledToolMajor,
		selectedBy string,
		now time.Time,
		recordConfirmation bool,
	) error
}
