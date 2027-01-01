package machines

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func launchableTools(ctx context.Context, spawnable func(context.Context, int64) (map[int64][]domain.Installation, error), logger *slog.Logger, machines []machinesports.OverviewMachineRow) (map[int64][]string, map[int64]struct{}) {
	out := make(map[int64][]string)
	failed := make(map[int64]struct{})
	if spawnable == nil {
		for _, mr := range machines {
			failed[mr.ID] = struct{}{}
		}
		return out, failed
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
			for _, mr := range machines {
				if mr.OwnerUserID == owner {
					failed[mr.ID] = struct{}{}
				}
			}
			continue
		}
		for machineID, installations := range byMachine {
			for _, inst := range installations {
				out[machineID] = append(out[machineID], inst.Tool)
			}
		}
	}
	return out, failed
}
