package machines

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func (s *Service) SetActiveMajor(
	ctx context.Context,
	actor domain.Actor,
	machineID int64,
	tool string,
	major string,
	confirmUntested bool,
	now time.Time,
) (domain.ActiveMajorResult, error) {
	target, err := s.activeMajorTarget(ctx, actor, machineID, tool)
	if err != nil {
		return domain.ActiveMajorResult{}, err
	}
	chosen, needsConfirm, ref := domain.CheckSetActiveMajor(target.Installation, target.Machine, major, confirmUntested)
	if ref != nil {
		return domain.ActiveMajorResult{}, ref
	}
	selectedBy := actor.Handle()
	write := func(txCtx context.Context) error {
		return s.stores.ActiveMajors.SetInstallationActiveMajor(
			txCtx, target.Installation.ID, target.MachineID, target.Installation.Tool, chosen, selectedBy, now, needsConfirm,
		)
	}
	if s.stores.Tx != nil {
		err = s.stores.Tx.WithinTx(ctx, write)
	} else {
		err = write(ctx)
	}
	if err != nil {
		return domain.ActiveMajorResult{}, err
	}
	return domain.ActiveMajorResult{
		ActiveMajor:     chosen.Major,
		SelectedMajorBy: selectedBy,
		SelectedMajorAt: now,
	}, nil
}

func (s *Service) activeMajorTarget(ctx context.Context, actor domain.Actor, machineID int64, tool string) (machinesports.ActiveMajorTarget, error) {
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return machinesports.ActiveMajorTarget{}, domain.Forbidden(apiv3.CodeNotOperator,
			"Only the human owner of the machine can change the active major version of a tool.", "Sign in to the web interface.")
	}
	if s.stores.ActiveMajors == nil {
		return machinesports.ActiveMajorTarget{}, fmt.Errorf("active major store not configured")
	}
	target, err := s.stores.ActiveMajors.GetActiveMajorTarget(ctx, machineID, actor.UserID, tool)
	if errors.Is(err, domain.ErrNotFound) {
		return target, domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Choose one of your active machines.")
	}
	if err == nil && target.Installation.ID == 0 {
		return target, domain.NotFound(apiv3.CodeNotFound,
			fmt.Sprintf("Tool %q is not installed on machine %q.", tool, target.Machine), "Reload the Machines page.")
	}
	return target, err
}
