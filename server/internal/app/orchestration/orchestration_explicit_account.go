package orchestration

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func validateInstallationAccountInput(ai InstallationAccountInput, idx int, tool string) (string, string, error) {
	prov := strings.ToLower(strings.TrimSpace(ai.Provider))
	if prov == "" {
		prov = domain.ProviderOfTool(tool)
	}
	if prov == "" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].provider is required for tool %q.", idx, tool),
			"Provide a non-empty provider for each entry in accounts[].",
			apiv3.FieldProblem{Name: "accounts", Problem: "provider is required"},
		)
	}
	accType := strings.ToLower(strings.TrimSpace(ai.AccountType))
	if accType == "" {
		accType = domain.AccountTypeSubscription
	}
	if !domain.IsValidAccountType(accType) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].account_type %q is invalid.", idx, ai.AccountType),
			"Use subscription, api, or local.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid account_type"},
		)
	}
	if accType == domain.AccountTypeAPI {
		if ref := domain.CheckAPIAccountDeclaration(ai.AccountKey, ai.AccountLabel); ref != nil {
			return "", "", ref
		}
	}
	if strings.TrimSpace(string(ai.BillingTier)) != "" && !domain.IsValidBillingTier(string(ai.BillingTier)) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].billing_tier %q is invalid.", idx, ai.BillingTier),
			"Use local, free, or paid.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid billing_tier"},
		)
	}
	if ai.MaxSlots != nil && *ai.MaxSlots <= 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].max_slots must be positive.", idx),
			"Provide a positive integer for max_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "max_slots must be positive"},
		)
	}
	if ai.AvailableSlots != nil && *ai.AvailableSlots < 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].available_slots must be non-negative.", idx),
			"Provide a non-negative integer for available_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "available_slots must be non-negative"},
		)
	}
	if !domain.IsValidInstallationAccountStatus(ai.Status) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].status %q is invalid.", idx, ai.Status),
			"Use ready, busy, or offline.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid status"},
		)
	}
	return prov, accType, nil
}

func FindOwnerAccountByID(accounts []domain.ToolAccount, id int64) (domain.ToolAccount, bool) {
	for _, a := range accounts {
		if a.ID == id {
			return a, true
		}
	}
	return domain.ToolAccount{}, false
}

func DeclaredModelsForAccount(inst domain.Installation, accountID int64) []string {
	var ids []string
	for _, ia := range inst.Accounts {
		if ia.ToolAccountID == accountID {
			ids = append(ids, domain.ExtractDeclaredModelIDsFromArray(ia.Models)...)
		}
	}
	return ids
}

func (s *Service) launchPrepareExplicitAccount(
	ctx context.Context,
	refusalCtx launchRefusalContext,
	mach domain.Machine,
	snap launchMachineSnapshot,
	sel launchSelection,
) (launchSelection, error) {
	accID := *sel.AccountID
	acc, ok := FindOwnerAccountByID(snap.ownerAccounts, accID)
	if !ok {
		ref := domain.ExplicitAccountNotFoundRefusal(accID)
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	if sel.Provider == "" {
		sel.Provider = strings.ToLower(strings.TrimSpace(acc.Provider))
	}
	if !IsAPIKeyAccount(acc) {
		return sel, nil
	}
	if ref := domain.CheckExplicitAccountLaunch(acc, mach.Name, sel.Tool, sel.Model, nil, s.clock.Now().UTC()); ref != nil {
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	var targetInst *domain.Installation
	for i := range snap.available {
		inst := &snap.available[i]
		if servesTool(*inst, sel.Tool) && domain.InstallationBindsAccount(*inst, accID) {
			targetInst = inst
			break
		}
	}
	if targetInst == nil {
		ref, err := s.UnboundAccountRefusal(ctx, acc, snap.available, sel.Tool, mach.ID, mach.Name)
		if err != nil {
			return sel, err
		}
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	ref, err := s.CheckAccountAccess(ctx, acc, *targetInst, mach.ID, mach.Name)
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
		ref := domain.ExplicitAccountModelRequiredRefusal(acc, mach.Name, sel.Tool, DeclaredModelsForAccount(*targetInst, accID))
		s.notifyLaunchRefusal(ctx, refusalCtx, sel, ref)
		return sel, ref
	}
	return sel, nil
}

func IsAPIKeyAccount(acc domain.ToolAccount) bool {
	return domain.IsAPIAccount(acc) || acc.CredentialCustody == domain.CredentialCustodyOdeaManaged
}
