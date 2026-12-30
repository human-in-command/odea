package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func (s *Service) RequestToolUpdate(ctx context.Context, actor domain.Actor, machineID int64, tool string, now time.Time) (domain.ToolUpdateRequested, error) {
	target, err := s.toolUpdateTarget(ctx, actor, machineID, tool)
	if err != nil {
		return domain.ToolUpdateRequested{}, err
	}
	open, err := s.openToolUpdate(ctx, target)
	if !errors.Is(err, domain.ErrNotFound) {
		return open, err
	}
	online := domain.IsMachineOnline(domain.MachineLiveness{ConnectorSeenAt: target.LastActivityAt}, now, domain.MachineConnectorWindow, domain.MachineSessionWindow)
	if refusal := domain.CheckToolUpdateRequest(domain.ToolUpdateRequest{
		Machine: target.Machine, Tool: target.Tool, Installed: target.Version, Available: target.AvailableVersion,
		Capabilities: target.Capabilities, Online: online,
	}); refusal != nil {
		return domain.ToolUpdateRequested{}, refusal
	}
	parameters, err := json.Marshal(apiv3.ToolUpdateParameters{
		AvailableVersion: target.AvailableVersion, MachineID: target.MachineID, Tool: target.Tool, VersionBefore: target.Version,
	})
	if err != nil {
		return domain.ToolUpdateRequested{}, fmt.Errorf("encode tool update parameters: %w", err)
	}
	actionID, err := s.stores.ToolUpdates.CreateToolUpdateAction(ctx, target.InstallationID, actor.Handle(), parameters, now)
	if errors.Is(err, domain.ErrConflict) {
		return s.openToolUpdate(ctx, target)
	}
	if err != nil {
		return domain.ToolUpdateRequested{}, err
	}
	return domain.ToolUpdateRequested{MachineID: target.MachineID, ActionID: actionID, State: apiv3.ToolUpdateRequestedState}, nil
}

func (s *Service) toolUpdateTarget(ctx context.Context, actor domain.Actor, machineID int64, tool string) (machinesports.ToolUpdateTarget, error) {
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return machinesports.ToolUpdateTarget{}, domain.Forbidden(apiv3.CodeNotOperator,
			"Only the human owner of the machine can ask to update a tool.", "Sign in to the web interface.")
	}
	target, err := s.stores.ToolUpdates.GetToolUpdateTarget(ctx, machineID, actor.UserID, tool)
	if errors.Is(err, domain.ErrNotFound) {
		return target, domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Choose one of your active machines.")
	}
	if err == nil && target.InstallationID == 0 {
		return target, domain.NotFound(apiv3.CodeNotFound,
			fmt.Sprintf("Tool %q is not installed on machine %q.", tool, target.Machine), "Reload the Machines page.")
	}
	return target, err
}

func (s *Service) openToolUpdate(ctx context.Context, target machinesports.ToolUpdateTarget) (domain.ToolUpdateRequested, error) {
	actionID, state, err := s.stores.ToolUpdates.FindOpenToolUpdate(ctx, target.InstallationID)
	if err != nil {
		return domain.ToolUpdateRequested{}, err
	}
	return domain.ToolUpdateRequested{MachineID: target.MachineID, ActionID: actionID, State: apiv3.ToolUpdateState(state)}, nil
}
