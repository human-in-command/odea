package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type MachineLoadRepository interface {
	// A minute already stored is left as it is.
	AddMachineLoad(ctx context.Context, machineID int64, samples []domain.MachineLoadSample) (int64, error)
	// Each machine's latest minute comes back however old it is.
	ListMachineLoad(ctx context.Context, machineIDs []int64, since time.Time) (map[int64][]domain.MachineLoadSample, error)
}
