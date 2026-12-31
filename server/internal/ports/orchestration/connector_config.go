package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ConnectorConfigRepository persists connector inventory choices, machine
// folders, and repository end-check state.
type ConnectorConfigRepository interface {
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
	UpsertInventoryChoice(ctx context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error)
	ListMachineFolders(ctx context.Context, machineID int64, limit int) ([]string, error)
	GetSessionRepositoryInfo(ctx context.Context, sessionID int64) (domain.SessionRepositoryInfo, error)
	MarkSessionEndPrompted(ctx context.Context, sessionID int64, now time.Time) (bool, error)
	GetRepositoryEndContext(ctx context.Context, sessionID int64, authorLabel string) (domain.RepositoryEndContext, error)
}

// InventoryChoiceBatchReader reads the inventory choices of several machines in
// one query, grouped by machine ID (a machine without choice has no entry). It is
// a capability of its own, read by the spawnable installations of an owner (#1435).
type InventoryChoiceBatchReader interface {
	ListInventoryChoicesByMachines(ctx context.Context, machineIDs []int64) (map[int64][]domain.InventoryChoice, error)
}
