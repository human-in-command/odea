package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type ConnectorConfigRepository interface {
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
}
