package orchestration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type quadrupletResolution struct {
	InstID    *int64
	AccountID *int64
	Model     string
	Provider  string
	Refusal   *domain.Refusal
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

// resolveLaunchQuadruplet enforces the coherent (machine, tool, account, model)
// quadruplet once the target tool and model have been selected (explicitly or
// via arbitration). A model outside the target tool's declared catalog on the
// machine is refused with the list of available models, and the account is
// derived from the installation's model lists rather than from the tool's
// default account.
func (s *Service) resolveLaunchQuadruplet(
	ctx context.Context,
	ownerUserID int64,
	machineName string,
	availableInstallations []domain.Installation,
	targetInstID *int64,
	chosenTool, chosenModel, chosenProvider string,
	ownerAccounts []domain.ToolAccount,
) (quadrupletResolution, error) {
	res := quadrupletResolution{
		InstID:   targetInstID,
		Model:    strings.TrimSpace(chosenModel),
		Provider: strings.ToLower(strings.TrimSpace(chosenProvider)),
	}
	targetInst := findInstallationByIDOrTool(availableInstallations, targetInstID, chosenTool)
	if targetInst == nil {
		return res, nil
	}
	inst := *targetInst
	if strings.TrimSpace(inst.MachineName) == "" {
		inst.MachineName = machineName
	}
	id := inst.ID
	res.InstID = &id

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
			return quadrupletResolution{}, fmt.Errorf("list quotas for owner %d: %w", ownerUserID, err)
		}
		quotas = q
	}
	if needLocalActive && ownerUserID > 0 {
		openSessions, err := s.stores.Quotas.ListOpenSessionsForArbitration(ctx, ownerUserID)
		if err != nil {
			return quadrupletResolution{}, fmt.Errorf("list open sessions of owner %d: %w", ownerUserID, err)
		}
		activeByAccount = domain.CountActiveSessionsByAccount(openSessions)
	}

	resolved := domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation:      inst,
		ModelID:           res.Model,
		PreferredProvider: res.Provider,
		Accounts:          ownerAccounts,
		Quotas:            quotas,
		ActiveByAccount:   activeByAccount,
		Now:               s.clock.Now().UTC(),
	})
	if resolved.Suspended != nil {
		res.Refusal = resolved.Suspended
		return res, nil
	}
	if resolved.OutOfCatalog != nil {
		res.Refusal = resolved.OutOfCatalog
		return res, nil
	}
	if resolved.ResolvedModelID != "" {
		res.Model = resolved.ResolvedModelID
	}
	res.AccountID = resolved.AccountID
	if resolved.Provider != "" {
		res.Provider = resolved.Provider
	}
	return res, nil
}

// prepareHandoffQuadruplet validates the requested tool and model against the
// session's machine installations and resolves the coherent installation and
// account for the successor.
func (s *Service) prepareHandoffQuadruplet(
	ctx context.Context,
	actorKind domain.ActorKind,
	sess domain.SessionDetail,
	reqTool, reqModel, targetTool, finalModel, preferredProvider string,
	project handoffProject,
) (quadrupletResolution, error) {
	if strings.TrimSpace(targetTool) == "" {
		if ref := domain.CheckModelRequiresTool("", reqModel); ref != nil {
			return quadrupletResolution{Refusal: ref}, nil
		}
		return quadrupletResolution{Model: finalModel, Provider: preferredProvider}, nil
	}
	if sess.OwnerUserID <= 0 || sess.MachineID <= 0 {
		return quadrupletResolution{Model: finalModel, Provider: preferredProvider}, nil
	}
	allInstallations := project.machine
	if len(allInstallations) == 0 {
		var err error
		allInstallations, err = s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
		if err != nil {
			return quadrupletResolution{}, fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err)
		}
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if err != nil {
		return quadrupletResolution{}, fmt.Errorf("list inventory choices for machine %d: %w", sess.MachineID, err)
	}
	ownerAccounts := project.accounts
	if len(ownerAccounts) == 0 {
		ownerAccounts, err = s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
		if err != nil {
			return quadrupletResolution{}, fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err)
		}
	}
	declaredInstallations, availableInstallations, availableTools := filterAvailableInstallations(allInstallations, choices)
	// A successor is launched by the same rule as a spawn, asked for or inherited.
	if matchInstalledTool(targetTool, domain.NormalizeToolAlias(targetTool), availableInstallations) == nil {
		if inst := consentBlockedInstallation(targetTool, declaredInstallations, choices); inst != nil {
			return quadrupletResolution{Refusal: domain.ConsentRequiredRefusal(actorKind, sess.MachineName, inst.Tool)}, nil
		}
	}
	if reqTool != "" && len(declaredInstallations) > 0 {
		if matchInstalledTool(reqTool, reqTool, availableInstallations) == nil {
			why := fmt.Sprintf("Tool %q is not served by machine %q (no available tools).", reqTool, sess.MachineName)
			whatToDo := fmt.Sprintf("Verify tool installations and exclusions on machine %q.", sess.MachineName)
			if len(availableTools) > 0 {
				availList := strings.Join(availableTools, ", ")
				why = fmt.Sprintf("Tool %q is not served by machine %q (available: %s).", reqTool, sess.MachineName, availList)
				whatToDo = fmt.Sprintf("Choose one of the available tools on %s: %s.", sess.MachineName, availList)
			}
			return quadrupletResolution{
				Refusal: domain.InvalidInput(
					apiv3.CodeInvalidField,
					why,
					whatToDo,
					apiv3.FieldProblem{Name: "tool", Problem: "not served by target machine"},
				),
			}, nil
		}
	}
	return s.resolveLaunchQuadruplet(
		ctx, sess.OwnerUserID, sess.MachineName, availableInstallations, nil,
		targetTool, finalModel, preferredProvider, ownerAccounts,
	)
}

// handoffSpawnActionTarget returns the coherent target installation, account,
// provider, and owner accounts for a handoff's spawn action, never falling back
// to an installation's default tool_account_id on a multi-account mismatch.
func (s *Service) handoffSpawnActionTarget(
	ctx context.Context,
	sess domain.SessionDetail,
	prep preparedHandoff,
) (*int64, *int64, string, []domain.ToolAccount, error) {
	if prep.TargetInstID != nil && prep.TargetAccountID != nil {
		var accounts []domain.ToolAccount
		if len(prep.Project.accounts) > 0 {
			accounts = prep.Project.accounts
		} else if sess.OwnerUserID > 0 {
			var err error
			accounts, err = s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
			if err != nil {
				return nil, nil, "", nil, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
			}
		}
		return prep.TargetInstID, prep.TargetAccountID, prep.Provider, accounts, nil
	}
	return s.resolveHandoffTargetAccount(ctx, sess, prep.Tool, prep.Model, prep.Provider)
}

func applyHandoffOptionalParams(p *successorLaunchParams, prep preparedHandoff, approvedBy int64) {
	if prep.Model != "" {
		p.Model = &prep.Model
	}
	p.Reasoning = prep.Reasoning
	p.Level = prep.Level
	p.LevelFallback = prep.LevelFallback
	p.Isolation = prep.Isolation
	p.FallbackCredit = prep.FallbackCredit
	if approvedBy > 0 {
		p.ApprovedBy = approvedBy
	}
	if prep.LaunchChoice == domain.ChoiceOdea {
		p.Choice = domain.ChoiceOdea
	}
}

// resolveHandoffTargetAccount resolves the target installation and account for
// a handoff spawn action without ever falling back to an unrelated tool default.
func (s *Service) resolveHandoffTargetAccount(
	ctx context.Context,
	sess domain.SessionDetail,
	tool, model, provider string,
) (*int64, *int64, string, []domain.ToolAccount, error) {
	if sess.OwnerUserID <= 0 || sess.MachineID <= 0 || strings.TrimSpace(tool) == "" {
		return nil, nil, strings.ToLower(strings.TrimSpace(provider)), nil, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return nil, nil, "", nil, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return nil, nil, "", nil, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	if len(insts) == 0 {
		inst, fErr := s.stores.Installations.FindInstallationByMachineAndTool(ctx, sess.MachineID, tool)
		if fErr != nil && !errors.Is(fErr, domain.ErrNotFound) {
			return nil, nil, "", nil, domain.ReadFailed(fmt.Errorf("find installation on machine %d: %w", sess.MachineID, fErr))
		}
		if fErr == nil {
			insts = []domain.Installation{inst}
		}
	}
	quad, qErr := s.resolveLaunchQuadruplet(
		ctx, sess.OwnerUserID, sess.MachineName, insts, nil, tool, model, provider, accounts,
	)
	if qErr != nil {
		return nil, nil, "", nil, domain.ReadFailed(qErr)
	}
	if quad.Refusal != nil {
		return quad.InstID, nil, strings.ToLower(strings.TrimSpace(provider)), accounts, nil
	}
	return quad.InstID, quad.AccountID, quad.Provider, accounts, nil
}

// actionAccount is the account metadata of a spawn action; an empty field is
// left out of its parameters.
type actionAccount struct {
	provider    string
	id          int64
	label       string
	key         string
	accountType string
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
	return out
}

// PopulateActionAccountParams attaches the resolved account metadata to a spawn
// action's JSON parameters map.
func PopulateActionAccountParams(
	paramsMap map[string]any,
	targetAccountID *int64,
	chosenProvider string,
	accounts []domain.ToolAccount,
) {
	a := actionAccountOf(targetAccountID, chosenProvider, accounts)
	for _, f := range [][2]string{{"provider", a.provider}, {"account_label", a.label}, {"account_key", a.key}, {"account_type", a.accountType}} {
		if f[1] != "" {
			paramsMap[f[0]] = f[1]
		}
	}
	if a.id > 0 {
		paramsMap["tool_account_id"] = a.id
	}
}

// CreditSessionProviderInput identifies an open session for provider resolution.
type CreditSessionProviderInput struct {
	ToolAccountID *int64
	Model         string
	MachineID     int64
}

// ResolveSessionCreditProvider returns the provider of an open session for
// credit failover and reset wake-ups, preferring the session's own recorded
// tool_account_id and model-derived account before falling back to the
// installation's default provider.
func ResolveSessionCreditProvider(
	sess CreditSessionProviderInput,
	tool string,
	installations []domain.Installation,
	accounts []domain.ToolAccount,
	accountByID map[int64]domain.ToolAccount,
) string {
	if sess.ToolAccountID != nil && *sess.ToolAccountID > 0 {
		if acc, ok := accountByID[*sess.ToolAccountID]; ok {
			if prov := strings.ToLower(strings.TrimSpace(acc.Provider)); prov != "" {
				return prov
			}
		}
	}
	if m := strings.TrimSpace(sess.Model); m != "" && !domain.IsToolOwnPick(m) {
		for _, inst := range installations {
			if inst.MachineID != sess.MachineID {
				continue
			}
			if !strings.EqualFold(domain.NormalizeToolAlias(inst.Tool), domain.NormalizeToolAlias(tool)) {
				continue
			}
			res := domain.ResolveLaunchAccount(domain.LaunchAccountInput{
				Installation: inst,
				ModelID:      m,
				Accounts:     accounts,
			})
			if res.Provider != "" {
				return res.Provider
			}
			break
		}
	}
	if prov := domain.ToolInstallationsProviderOnMachine(tool, sess.MachineID, installations, accounts); prov != "" {
		return prov
	}
	return domain.ProviderOfTool(tool)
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
	return domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation:      targetInst,
		ModelID:           target.ID,
		PreferredProvider: target.Account,
		Accounts:          accounts,
		Quotas:            quotas,
		ActiveByAccount:   activeByAccount,
		Now:               now,
	})
}
