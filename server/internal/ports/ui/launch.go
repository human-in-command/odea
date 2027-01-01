package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type LaunchInventoryChoice struct {
	MachineID int64
	Kind      string
	Key       string
	State     string
}

type LaunchInstallationRow struct {
	Installation    domain.Installation
	Version         *string
	AccountProvider string
	AccountLabel    string
}

// Carries the activity and installation count to say truthfully when a connected machine offers no launch (#1039).
type LaunchMachineRow struct {
	MachineID      int64
	Name           string
	Kind           string
	LastActivityAt *time.Time
	Installations  int
}

type UILaunchRepository interface {
	ListLaunchInventoryChoices(ctx context.Context, userID int64) ([]LaunchInventoryChoice, error)
	ListSuspensionMarks(ctx context.Context, userID int64) ([]domain.ToolAccount, error)
	ListLaunchInstallations(ctx context.Context, userID int64) ([]LaunchInstallationRow, error)
	ListLaunchMachines(ctx context.Context, userID int64) ([]LaunchMachineRow, error)
	// Open or closed threads both count (#1039 first-thread folding).
	UserHasAnyThread(ctx context.Context, userID int64) (bool, error)
}
