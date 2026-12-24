package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type BrowseTarget struct {
	Machine      uiports.UIBrowseMachine
	Installation uiports.UIBrowseInstallation
}

// FindBrowseTarget finds the operator's machine by name and its installation, the one of
// the wanted tool or else the first.
func (s *Service) FindBrowseTarget(ctx context.Context, actor domain.Actor, machineName, toolName string) (BrowseTarget, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return BrowseTarget{}, err
	}
	var t BrowseTarget
	t.Machine, err = s.stores.Browse.GetBrowseMachine(ctx, userID, machineName)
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
	t.Installation, err = s.stores.Browse.FindBrowseInstallation(ctx, t.Machine.ID, toolName)
	if errors.Is(err, domain.ErrNotFound) {
		return t, domain.Conflict(
			apiv3.CodeBrowseRefused,
			fmt.Sprintf("No active installation found on machine %q for browsing.", machineName),
			"Ensure the connector is running and has declared at least one tool.",
		)
	}
	return t, err
}

func (s *Service) CreateBrowseAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error) {
	return s.stores.Browse.CreateBrowseAction(ctx, installationID, requesterHandle, domain.ActionTypeHostFSBrowse, parameters, now)
}

func (s *Service) GetBrowseActionState(ctx context.Context, actionID int64) (string, []byte, error) {
	return s.stores.Browse.GetBrowseActionState(ctx, actionID)
}

func (s *Service) CancelRequestedBrowseAction(ctx context.Context, actionID int64, result []byte, now time.Time) error {
	return s.stores.Browse.CancelRequestedBrowseAction(ctx, actionID, result, now)
}
