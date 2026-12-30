package orchestration

import (
	"context"

	"odea/server/internal/domain"
)

type memoryMachineAccess struct {
	rows map[[2]int64]domain.MachineAccountAccess
}

func (m *memoryMachineAccess) UpsertMachineAccountAccess(_ context.Context, access domain.MachineAccountAccess) error {
	if m.rows == nil {
		m.rows = map[[2]int64]domain.MachineAccountAccess{}
	}
	m.rows[[2]int64{access.MachineID, access.ToolAccountID}] = access
	return nil
}

func (m *memoryMachineAccess) FindMachineAccountAccess(_ context.Context, machineID, toolAccountID int64) (*domain.MachineAccountAccess, error) {
	access, ok := m.rows[[2]int64{machineID, toolAccountID}]
	if !ok {
		return nil, nil
	}
	return &access, nil
}
