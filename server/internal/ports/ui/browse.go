package ui

import (
	"context"
	"time"
)

type UIBrowseMachine struct {
	ID              int64
	CapabilitiesRaw []byte
}

type UIBrowseInstallation struct {
	ID   int64
	Tool string
}

type UIBrowseRepository interface {
	GetBrowseMachine(ctx context.Context, ownerUserID int64, machineName string) (UIBrowseMachine, error)
	// With an empty tool, the first installation of the machine is returned.
	FindBrowseInstallation(ctx context.Context, machineID int64, tool string) (UIBrowseInstallation, error)
	CreateBrowseAction(ctx context.Context, installationID int64, requesterHandle, actionType string, parameters []byte, now time.Time) (int64, error)
	GetBrowseActionState(ctx context.Context, actionID int64) (state string, result []byte, err error)
	CancelRequestedBrowseAction(ctx context.Context, actionID int64, result []byte, now time.Time) error
}
