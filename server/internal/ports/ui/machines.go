package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIInstallMachineLookup struct {
	ID         int64
	IsOperator bool
	Return     domain.MachineReturn
}

type UIReconnectRow struct {
	ID           string
	MachineID    *int64
	Tool         string
	Step         string
	URL          *string
	UserCode     *string
	AwaitingCode bool
	Message      *string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

type UIHandoffNoteRow struct {
	SessionID   int64
	State       domain.HandoffState
	Note        *string
	DepositedAt *time.Time
}

type UIMachinesRepository interface {
	LookupMachineForInstallCode(ctx context.Context, ownerUserID int64, machineName string) (UIInstallMachineLookup, error)
	CreateInstallationCode(ctx context.Context, ownerUserID int64, codeHash string, machineID *int64, now time.Time, createdBy string, expiresAt time.Time) error
	ListActiveOwnedMachineIDs(ctx context.Context, ownerUserID int64) ([]int64, error)
	ListUIReconnects(ctx context.Context, ownerUserID int64) ([]UIReconnectRow, error)
}

type UISessionMetaRepository interface {
	ListOwnedHandoffIDs(ctx context.Context, handoffIDs []int64, viewerUserID int64) (map[int64]bool, error)
	GetUIHandoffNote(ctx context.Context, handoffID, viewerUserID int64) (UIHandoffNoteRow, error)
	EnsureHumanAgent(ctx context.Context, userID int64, userLogin string) (agentID int64, handle string, err error)
}
