package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MachineLoadRepository keeps how busy each machine was, one UTC minute at a time.
type MachineLoadRepository interface {
	// AddMachineLoad stores the minutes of one machine and returns how many were
	// new: a minute already stored for that machine is left as it is.
	AddMachineLoad(ctx context.Context, machineID int64, samples []domain.MachineLoadSample) (int64, error)
	// ListMachineLoad returns, per machine, the minutes at or after since, plus
	// each machine's latest minute however old it is, in minute order.
	ListMachineLoad(ctx context.Context, machineIDs []int64, since time.Time) (map[int64][]domain.MachineLoadSample, error)
}
