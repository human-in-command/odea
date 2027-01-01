package machines

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func launchableTools(ctx context.Context, spawnable func(context.Context, int64) (map[int64][]domain.Installation, error), logger *slog.Logger, machines []machinesports.OverviewMachineRow) map[int64][]string {
	out := make(map[int64][]string)
	if spawnable == nil {
		return out
	}
	owners := make(map[int64]bool)
	for _, mr := range machines {
		owners[mr.OwnerUserID] = true
	}
	for owner := range owners {
		byMachine, err := spawnable(ctx, owner)
		if err != nil {
			if logger == nil {
				logger = slog.Default()
			}
			logger.WarnContext(ctx, "spawnable installations of the machines overview could not be read", "error", err)
			continue
		}
		for machineID, installations := range byMachine {
			for _, inst := range installations {
				out[machineID] = append(out[machineID], inst.Tool)
			}
		}
	}
	return out
}
