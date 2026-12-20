package ports

import (
	"context"
	"time"
)

// UIBrowseMachine is the operator's machine a folder browse runs on.
type UIBrowseMachine struct {
	ID              int64
	CapabilitiesRaw []byte
}

// UIBrowseInstallation is the installation that receives a browse action.
type UIBrowseInstallation struct {
	ID   int64
	Tool string
}

// UIBrowseRepository persists the folder browse of a machine: the target lookup, the
// browse action and its settling.
type UIBrowseRepository interface {
	// GetBrowseMachine returns the owner's active machine of that name, or domain.ErrNotFound.
	GetBrowseMachine(ctx context.Context, ownerUserID int64, machineName string) (UIBrowseMachine, error)
	// FindBrowseInstallation returns the machine's installation of the tool (the first one when
	// tool is empty), or domain.ErrNotFound.
	FindBrowseInstallation(ctx context.Context, machineID int64, tool string) (UIBrowseInstallation, error)
	CreateBrowseAction(ctx context.Context, installationID int64, requesterHandle, actionType string, parameters []byte, now time.Time) (int64, error)
	GetBrowseActionState(ctx context.Context, actionID int64) (state string, result []byte, err error)
	// CancelRequestedBrowseAction cancels the action when nobody took it yet.
	CancelRequestedBrowseAction(ctx context.Context, actionID int64, result []byte, now time.Time) error
}
