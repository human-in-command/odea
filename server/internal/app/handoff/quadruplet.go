package handoff

import (
	"context"
	"errors"
	"fmt"
	"strings"

	launchapp "odea/server/internal/app/launch"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) prepareHandoffQuadruplet(
	ctx context.Context,
	input RequestHandoffInput,
	sess domain.SessionDetail,
	reqTool, reqModel, targetTool, finalModel, preferredProvider string,
	preferredAccountID *int64,
	project handoffProject,
) (launchapp.QuadrupletResolution, string, error) {
	actorKind := input.ActorKind
	if strings.TrimSpace(targetTool) == "" {
		if ref := domain.CheckModelRequiresTool("", reqModel); ref != nil {
			return launchapp.QuadrupletResolution{Refusal: ref}, "", nil
		}
		return launchapp.QuadrupletResolution{LaunchTarget: domain.LaunchTarget{Model: finalModel, Provider: preferredProvider}}, "", nil
	}
	if sess.OwnerUserID <= 0 || sess.MachineID <= 0 {
		return launchapp.QuadrupletResolution{LaunchTarget: domain.LaunchTarget{Model: finalModel, Provider: preferredProvider}}, "", nil
	}
	allInstallations := project.machine
	if len(allInstallations) == 0 {
		var err error
		allInstallations, err = s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
		if err != nil {
			return launchapp.QuadrupletResolution{}, "", fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err)
		}
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if err != nil {
		return launchapp.QuadrupletResolution{}, "", fmt.Errorf("list inventory choices for machine %d: %w", sess.MachineID, err)
	}
	ownerAccounts := project.accounts
	if len(ownerAccounts) == 0 {
		ownerAccounts, err = s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
		if err != nil {
			return launchapp.QuadrupletResolution{}, "", fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err)
		}
	}
	declaredInstallations, availableInstallations, availableTools := toolaccountsapp.FilterAvailableInstallations(allInstallations, choices)
	// A successor is launched by the same rule as a spawn, asked for or inherited.
	if toolaccountsapp.MatchInstalledTool(targetTool, domain.NormalizeToolAlias(targetTool), availableInstallations) == nil {
		if inst := toolaccountsapp.ConsentBlockedInstallation(targetTool, declaredInstallations, choices); inst != nil {
			return launchapp.QuadrupletResolution{Refusal: domain.ConsentRequiredRefusal(actorKind, sess.MachineName, inst.Tool)}, "", nil
		}
	}
	if reqTool != "" && len(declaredInstallations) > 0 {
		if toolaccountsapp.MatchInstalledTool(reqTool, reqTool, availableInstallations) == nil {
			if toolaccountsapp.MissingSubscriptionInstallation(reqTool, reqTool, declaredInstallations, choices) != nil {
				return launchapp.QuadrupletResolution{Refusal: domain.MissingSubscriptionRefusal(reqTool, sess.MachineName)}, "", nil
			}
			why := fmt.Sprintf("Tool %q is not served by machine %q (no available tools).", reqTool, sess.MachineName)
			whatToDo := fmt.Sprintf("Verify tool installations and exclusions on machine %q.", sess.MachineName)
			if len(availableTools) > 0 {
				availList := strings.Join(availableTools, ", ")
				why = fmt.Sprintf("Tool %q is not served by machine %q (available: %s).", reqTool, sess.MachineName, availList)
				whatToDo = fmt.Sprintf("Choose one of the available tools on %s: %s.", sess.MachineName, availList)
			}
			return launchapp.QuadrupletResolution{
				Refusal: domain.InvalidInput(
					apiv3.CodeInvalidField,
					why,
					whatToDo,
					apiv3.FieldProblem{Name: "tool", Problem: "not served by target machine"},
				),
			}, "", nil
		}
	}
	quad, err := s.launches.ResolveLaunchQuadruplet(
		ctx, sess.OwnerUserID, sess.MachineName, availableInstallations, nil,
		targetTool, finalModel, preferredProvider, preferredAccountID, ownerAccounts,
	)
	if err != nil || quad.Refusal != nil {
		return quad, "", err
	}
	inst := toolaccountsapp.FindInstallationByIDOrTool(availableInstallations, quad.InstallationID, targetTool)
	if inst == nil {
		return quad, "", nil
	}
	if input.HibernationWake {
		sameTool := strings.EqualFold(domain.NormalizeToolAlias(targetTool), domain.NormalizeToolAlias(domain.InferSessionTool(sess.Adapter, sess.AgentType)))
		dec, ref := domain.ResolveHibernationWakeMajor(sess.ToolVersionMajor, sameTool, input.HasHandoffNote, *inst, sess.MachineName)
		if ref != nil {
			quad.Refusal = ref
			return quad, "", nil
		}
		return quad, dec.TargetMajor, nil
	}
	if domain.InstallationAwaitsMajorConfirmation(*inst) {
		quad.Refusal = domain.HandoffUntestedMajorRefusal(*inst, sess.MachineName)
		return quad, "", nil
	}
	return quad, strings.TrimSpace(inst.VersionMajor), nil
}

// Never falls back to the installation's default tool_account_id on a multi-account mismatch.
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
	return s.resolveHandoffTargetAccount(ctx, sess, prep.Tool, prep.Model, prep.Provider, prep.TargetAccountID)
}

func applyHandoffOptionalParams(p *apiv3.SpawnParameters, prep preparedHandoff, approvedBy int64) {
	if prep.TargetMajor != "" {
		p.ToolVersionMajor = prep.TargetMajor
	}
	if prep.Model != "" {
		p.Model = &prep.Model
	}
	p.Reasoning = prep.Reasoning
	if prep.Level != "" {
		p.Level = &prep.Level
	}
	p.LevelFallback = prep.LevelFallback
	p.Isolation = prep.Isolation
	p.PromptCacheTTL = prep.PromptCacheTTL
	p.PromptCacheOrigin = prep.PromptCacheOrigin
	p.FallbackCredit = prep.FallbackCredit
	if approvedBy > 0 {
		p.ApprovedBy = approvedBy
	}
	if prep.LaunchChoice == domain.ChoiceOdea {
		choice := domain.ChoiceOdea
		p.Choice = &choice
	}
	if len(prep.TriedTools) > 0 {
		p.TriedTools = append([]string(nil), prep.TriedTools...)
	}
}

// Never falls back to an unrelated tool's default account.
func (s *Service) resolveHandoffTargetAccount(
	ctx context.Context,
	sess domain.SessionDetail,
	tool, model, provider string,
	preferredAccountID *int64,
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
	quad, qErr := s.launches.ResolveLaunchQuadruplet(
		ctx, sess.OwnerUserID, sess.MachineName, insts, nil, tool, model, provider, preferredAccountID, accounts,
	)
	if qErr != nil {
		return nil, nil, "", nil, domain.ReadFailed(qErr)
	}
	if quad.Refusal != nil {
		return quad.InstallationID, nil, strings.ToLower(strings.TrimSpace(provider)), accounts, nil
	}
	return quad.InstallationID, quad.AccountID, quad.Provider, accounts, nil
}
