package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIInstallMachineLookup holds the machine lookup fields needed when issuing
// an installation code for an existing machine.
type UIInstallMachineLookup struct {
	ID         int64
	IsOperator bool
	Return     domain.MachineReturn
}

// UIReconnectRow holds a persisted reconnect_streams entry.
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

// UIHandoffNoteRow holds a handoff note row returned to the UI.
type UIHandoffNoteRow struct {
	SessionID   int64
	State       domain.HandoffState
	Note        *string
	DepositedAt *time.Time
}

// UIMachinesRepository provides persistence for UI installation codes, owned
// machine wakeups, launch weights, and reconnect stream listings.
type UIMachinesRepository interface {
	LookupMachineForInstallCode(ctx context.Context, ownerUserID int64, machineName string) (UIInstallMachineLookup, error)
	CreateInstallationCode(ctx context.Context, ownerUserID int64, codeHash string, machineID *int64, now time.Time, createdBy string, expiresAt time.Time) error
	ListActiveOwnedMachineIDs(ctx context.Context, ownerUserID int64) ([]int64, error)
	SetToolAccountLaunchWeight(ctx context.Context, accountID, ownerUserID int64, weight domain.LaunchWeight, now time.Time) (string, error)
	ListUIReconnects(ctx context.Context, ownerUserID int64) ([]UIReconnectRow, error)
}

// UISessionMetaRepository provides persistence for handoff visibility/notes,
// session role edits, and human agent provisioning.
type UISessionMetaRepository interface {
	ListOwnedHandoffIDs(ctx context.Context, handoffIDs []int64, viewerUserID int64) (map[int64]bool, error)
	GetUIHandoffNote(ctx context.Context, handoffID, viewerUserID int64) (UIHandoffNoteRow, error)
	UpdateUISessionRole(ctx context.Context, sessionID, ownerUserID int64, role string) (string, error)
	EnsureHumanAgent(ctx context.Context, userID int64, userLogin string) (agentID int64, handle string, err error)
}
