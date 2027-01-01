package launch

import (
	"context"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

func (s *Service) checkLaunchMajor(ctx context.Context, request LaunchSessionInput, refusalCtx launchRefusalContext, machineName string, snap launchMachineSnapshot, sel launchSelection) (*domain.Installation, error) {
	inst := toolaccounts.FindInstallationByIDOrTool(snap.available, sel.InstallationID, sel.Tool)
	if inst == nil || !domain.InstallationAwaitsMajorConfirmation(*inst) {
		return nil, nil
	}
	if !request.ConfirmUntestedVersion {
		ref := domain.UntestedMajorRefusal(*inst, machineName)
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return nil, ref
	}
	return inst, nil
}

func (s *Service) recordMajorConfirmationInTx(txCtx context.Context, input launchCreationInput, confirmedBy string) error {
	inst := input.confirmMajor
	if inst == nil {
		return nil
	}
	return s.stores.MajorConfirmations.RecordMajorConfirmation(txCtx, domain.MajorConfirmation{
		MachineID:    inst.MachineID,
		Tool:         inst.Tool,
		VersionMajor: inst.VersionMajor,
		ConfirmedBy:  confirmedBy,
		ConfirmedAt:  input.now,
	})
}
