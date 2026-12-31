package orchestration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type QuadrupletResolution struct {
	domain.LaunchTarget
	Refusal *domain.Refusal
}

func needsAccountMarginInputs(inst domain.Installation, accounts []domain.ToolAccount) (needQuotas, needLocalActive bool) {
	if len(inst.Accounts) > 1 {
		needQuotas = true
	}
	provCount := make(map[string]int, len(accounts))
	localCount := 0
	for _, a := range accounts {
		prov := strings.ToLower(strings.TrimSpace(a.Provider))
		if prov != "" {
			provCount[prov]++
			if provCount[prov] > 1 {
				needQuotas = true
			}
		}
		if domain.EffectiveAccountBillingTier(a) == domain.BillingTierLocal {
			localCount++
		}
	}
	if localCount > 1 {
		needLocalActive = true
	}
	return needQuotas, needLocalActive
}

// ResolveLaunchQuadruplet enforces the coherent (machine, tool, account, model)
// quadruplet once the target tool and model have been selected (explicitly or
// via arbitration). A model outside the target tool's declared catalog on the
// machine is refused with the list of available models, and the account is
// derived from the installation's model lists rather than from the tool's
// default account.
func (s *Service) ResolveLaunchQuadruplet(
	ctx context.Context,
	ownerUserID int64,
	machineName string,
	availableInstallations []domain.Installation,
	targetInstID *int64,
	chosenTool, chosenModel, chosenProvider string,
	preferredAccountID *int64,
	ownerAccounts []domain.ToolAccount,
) (QuadrupletResolution, error) {
	res := QuadrupletResolution{LaunchTarget: domain.LaunchTarget{
		InstallationID: targetInstID,
		Model:          strings.TrimSpace(chosenModel),
		Provider:       strings.ToLower(strings.TrimSpace(chosenProvider)),
	}}
	targetInst := findInstallationByIDOrTool(availableInstallations, targetInstID, chosenTool)
	if targetInst == nil {
		return res, nil
	}
	inst := *targetInst
	if strings.TrimSpace(inst.MachineName) == "" {
		inst.MachineName = machineName
	}
	id := inst.ID
	res.InstallationID = &id

	if res.Model != "" && !domain.IsToolOwnPick(res.Model) && domain.InstallationDeclaresCatalog(inst) {
		resolvedID, ok := domain.MatchInstallationModel(inst, res.Model)
		if !ok {
			res.Refusal = domain.ModelNotInToolCatalogRefusal(
				inst.MachineName, chosenTool, res.Model, domain.InstallationAvailableModels(inst),
			)
			return res, nil
		}
		res.Model = resolvedID
	}

	var (
		quotas          []domain.QuotaWindow
		activeByAccount map[int64]int
	)
	needQuotas, needLocalActive := needsAccountMarginInputs(inst, ownerAccounts)
	if needQuotas && ownerUserID > 0 {
		q, err := s.stores.Quotas.ListQuotasByOwner(ctx, ownerUserID)
		if err != nil {
			return QuadrupletResolution{}, fmt.Errorf("list quotas for owner %d: %w", ownerUserID, err)
		}
		quotas = q
	}
	if needLocalActive && ownerUserID > 0 {
		openSessions, err := s.stores.Quotas.ListOpenSessionsForArbitration(ctx, ownerUserID)
		if err != nil {
			return QuadrupletResolution{}, fmt.Errorf("list open sessions of owner %d: %w", ownerUserID, err)
		}
		activeByAccount = domain.CountActiveSessionsByAccount(openSessions)
	}

	resolved := domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation:       inst,
		ModelID:            res.Model,
		PreferredProvider:  res.Provider,
		PreferredAccountID: preferredAccountID,
		Accounts:           ownerAccounts,
		Quotas:             quotas,
		ActiveByAccount:    activeByAccount,
		Now:                s.clock.Now().UTC(),
	})
	if resolved.Suspended != nil {
		res.Refusal = resolved.Suspended
		return res, nil
	}
	if resolved.Ended != nil {
		res.Refusal = resolved.Ended
		return res, nil
	}
	if resolved.OutOfCatalog != nil {
		res.Refusal = resolved.OutOfCatalog
		return res, nil
	}
	if resolved.ResolvedModelID != "" {
		res.Model = resolved.ResolvedModelID
	}
	if preferredAccountID != nil && *preferredAccountID > 0 && resolved.AccountID == nil {
		if acc, ok := FindOwnerAccountByID(ownerAccounts, *preferredAccountID); ok {
			res.Refusal = domain.ExplicitAccountNotBoundRefusal(acc, inst.MachineName, chosenTool)
		} else {
			res.Refusal = domain.ExplicitAccountNotFoundRefusal(*preferredAccountID)
		}
		return res, nil
	}
	res.AccountID = resolved.AccountID
	if resolved.Provider != "" {
		res.Provider = resolved.Provider
	}
	return res, nil
}

// actionAccount is the account metadata of a spawn action; an empty field is
// left out of its parameters.
type actionAccount struct {
	provider    string
	id          int64
	label       string
	key         string
	accountType string
	accessMode  domain.AccessMode
	custody     domain.CredentialCustody
	payer       domain.AllowancePayer
}

func actionAccountOf(targetAccountID *int64, chosenProvider string, accounts []domain.ToolAccount) actionAccount {
	var out actionAccount
	var resolved *domain.ToolAccount
	if targetAccountID != nil && *targetAccountID > 0 {
		out.id = *targetAccountID
		for i := range accounts {
			if accounts[i].ID == *targetAccountID {
				resolved = &accounts[i]
				break
			}
		}
	}
	out.provider = strings.ToLower(strings.TrimSpace(chosenProvider))
	if resolved == nil {
		return out
	}
	if out.provider == "" {
		out.provider = strings.ToLower(strings.TrimSpace(resolved.Provider))
	}
	out.label = strings.TrimSpace(resolved.Label)
	out.key = strings.TrimSpace(resolved.Key)
	out.accountType = strings.TrimSpace(resolved.Type)
	if resolved.CredentialCustody == domain.CredentialCustodyOdeaManaged {
		out.accessMode, out.custody = resolved.AccessMode, resolved.CredentialCustody
		out.payer = domain.AccountPayer(*resolved)
	}
	return out
}

func PopulateActionAccountParams(
	params *apiv3.SpawnParameters,
	targetAccountID *int64,
	chosenProvider string,
	accounts []domain.ToolAccount,
) {
	setSpawnAccount(params, actionAccountOf(targetAccountID, chosenProvider, accounts))
}

func setSpawnAccount(p *apiv3.SpawnParameters, a actionAccount) {
	p.Provider = a.provider
	p.ToolAccountID = a.id
	p.AccountLabel, p.AccountKey, p.AccountType = a.label, a.key, a.accountType
	p.AccessMode, p.CredentialCustody, p.Payer = a.accessMode, a.custody, a.payer
}

// ResolveFailoverTargetAccount resolves the target account for a credit-failover launch.
func ResolveFailoverTargetAccount(
	targetInst domain.Installation,
	target domain.AvailableModel,
	accounts []domain.ToolAccount,
	quotas []domain.QuotaWindow,
	activeByAccount map[int64]int,
	now time.Time,
) domain.LaunchAccountResult {
	var preferredAcc *int64
	if target.ToolAccountID > 0 {
		id := target.ToolAccountID
		preferredAcc = &id
	}
	return domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation:       targetInst,
		ModelID:            target.ID,
		PreferredProvider:  target.Account,
		PreferredAccountID: preferredAcc,
		Accounts:           accounts,
		Quotas:             quotas,
		ActiveByAccount:    activeByAccount,
		Now:                now,
	})
}
