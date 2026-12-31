package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type ConnectorConfigRepository interface {
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
	UpsertInventoryChoice(ctx context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error)
	ListMachineFolders(ctx context.Context, machineID int64, limit int) ([]string, error)
}

// A machine without a choice has no entry.
// Its own capability, read by the spawnable installations of an owner (#1435).
type InventoryChoiceBatchReader interface {
	ListInventoryChoicesByMachines(ctx context.Context, machineIDs []int64) (map[int64][]domain.InventoryChoice, error)
}
