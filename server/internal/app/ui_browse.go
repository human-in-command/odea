package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// BrowseTarget is the machine and installation a folder browse runs on.
type BrowseTarget struct {
	Machine      ports.UIBrowseMachine
	Installation ports.UIBrowseInstallation
}

// FindBrowseTarget finds the operator's machine by name and its installation, the one of
// the wanted tool or else the first.
func (s *UIService) FindBrowseTarget(ctx context.Context, actor domain.Actor, machineName, toolName string) (BrowseTarget, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return BrowseTarget{}, err
	}
	var t BrowseTarget
	t.Machine, err = s.repo.GetBrowseMachine(ctx, userID, machineName)
	if errors.Is(err, domain.ErrNotFound) {
		return t, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Machine %q was not found.", machineName),
			"Verify the machine name.",
		)
	}
	if err != nil {
		return t, err
	}
	t.Installation, err = s.repo.FindBrowseInstallation(ctx, t.Machine.ID, toolName)
	if errors.Is(err, domain.ErrNotFound) {
		return t, domain.Conflict(
			apiv3.RefusalCode("browse_refused"),
			fmt.Sprintf("No active installation found on machine %q for browsing.", machineName),
			"Ensure the connector is running and has declared at least one tool.",
		)
	}
	return t, err
}

// CreateBrowseAction records the browse action of the target installation.
func (s *UIService) CreateBrowseAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error) {
	return s.repo.CreateBrowseAction(ctx, installationID, requesterHandle, domain.ActionTypeHostFSBrowse, parameters, now)
}

// GetBrowseActionState returns the state and result of a browse action.
func (s *UIService) GetBrowseActionState(ctx context.Context, actionID int64) (string, []byte, error) {
	return s.repo.GetBrowseActionState(ctx, actionID)
}

// CancelRequestedBrowseAction cancels a browse action nobody took yet.
func (s *UIService) CancelRequestedBrowseAction(ctx context.Context, actionID int64, result []byte, now time.Time) error {
	return s.repo.CancelRequestedBrowseAction(ctx, actionID, result, now)
}
