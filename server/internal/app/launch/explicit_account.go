package launch

import (
	"context"
	"strings"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

func (s *Service) launchPrepareExplicitAccount(
	ctx context.Context,
	refusalCtx launchRefusalContext,
	mach domain.Machine,
	snap launchMachineSnapshot,
	sel launchSelection,
) (launchSelection, error) {
	accID := *sel.AccountID
	acc, ok := toolaccounts.FindOwnerAccountByID(snap.ownerAccounts, accID)
	if !ok {
		ref := domain.ExplicitAccountNotFoundRefusal(accID)
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	if sel.Provider == "" {
		sel.Provider = strings.ToLower(strings.TrimSpace(acc.Provider))
	}
	if !toolaccounts.IsAPIKeyAccount(acc) {
		return sel, nil
	}
	if ref := domain.CheckExplicitAccountLaunch(acc, mach.Name, sel.Tool, sel.Model, nil, s.clock.Now().UTC()); ref != nil {
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	var targetInst *domain.Installation
	for i := range snap.available {
		inst := &snap.available[i]
		if toolaccounts.ServesTool(*inst, sel.Tool) && domain.InstallationBindsAccount(*inst, accID) {
			targetInst = inst
			break
		}
	}
	if targetInst == nil {
		ref, err := s.accounts.UnboundAccountRefusal(ctx, acc, snap.available, sel.Tool, mach.ID, mach.Name)
		if err != nil {
			return sel, err
		}
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	ref, err := s.accounts.CheckAccountAccess(ctx, acc, *targetInst, mach.ID, mach.Name)
	if err != nil {
		return sel, err
	}
	if ref != nil {
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	if sel.Tool == "" {
		sel.Tool = targetInst.Tool
		id := targetInst.ID
		sel.InstallationID = &id
	}
	if domain.IsToolOwnPick(sel.Model) {
		ref := domain.ExplicitAccountModelRequiredRefusal(acc, mach.Name, sel.Tool, toolaccounts.DeclaredModelsForAccount(*targetInst, accID))
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	return sel, nil
}
