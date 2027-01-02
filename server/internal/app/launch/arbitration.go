package launch

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// launchCheckSomeToolAvailable refuses a machine with no tool to pick from: the
// consent it waits for is named before the generic refusal.
func (s *Service) launchCheckSomeToolAvailable(ctx context.Context, actorKind domain.ActorKind, rc launchRefusalContext, machineName string, snap launchMachineSnapshot, sel launchSelection) error {
	if len(snap.available) > 0 {
		return nil
	}
	if inst := toolaccounts.ConsentBlockedInstallation("", snap.declared, snap.choices); inst != nil {
		ref := domain.ConsentRequiredRefusal(actorKind, machineName, inst.Tool)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	if len(snap.declared) == 0 {
		return nil
	}
	ref := domain.InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("No confirmed spawnable tools are available on machine %q.", machineName),
		fmt.Sprintf("Confirm at least one installed tool on %s in the Machines view.", machineName),
		apiv3.FieldProblem{Name: "tool", Problem: "no confirmed tool available on target machine"},
	)
	s.notifyLaunchRefusal(ctx, rc, sel, ref)
	return ref
}

func (s *Service) launchArbitrateUnsetToolModel(ctx context.Context, actorKind domain.ActorKind, in LaunchSessionInput, rc launchRefusalContext, machineName string, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, usableInstallations []domain.Installation, rank int, sel launchSelection, exclude []domain.TriedAttempt) (int, launchSelection, error) {
	if rank == 0 && sel.Tool == "" && sel.Model == "" {
		rank = domain.StandardRank
	}
	if err := s.launchCheckSomeToolAvailable(ctx, actorKind, rc, machineName, snap, sel); err != nil {
		return rank, sel, err
	}
	sel.effort = strings.TrimSpace(in.Reasoning)
	if sel.effort != "" {
		sel.levelReason = "effort " + sel.effort + " was asked"
	}
	if sel.Tool == "" && len(snap.unsuspended) > 0 && len(usableInstallations) == 0 {
		ref := domain.NoToolForProject(project, machineName)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return rank, sel, ref
	}
	if sel.Tool == "" && sel.Model == "" && rank > 0 && len(snap.available) > 0 {
		var choice *domain.ArbitrationChoice
		var err error
		if project.ClientZDR {
			choice, err = s.accounts.PickForClient(ctx, toolaccounts.ClientPick{
				OwnerUserID: ownerUserID, Rank: rank, Installations: usableInstallations, Kind: "spawn", Project: project, Exclude: exclude,
			})
		} else {
			choice, err = s.accounts.ArbitrateForRank(ctx, ownerUserID, rank, usableInstallations, project, "spawn", exclude)
		}
		if ref := asRefusal(err); ref != nil {
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return rank, sel, ref
		}
		if err != nil {
			return rank, sel, err
		}
		if choice != nil {
			sel.takeChoice(choice)
		} else if len(exclude) > 0 {
			// A retry chain (#1007 A): the arbitration found nothing among the
			// subscriptions not yet tried — no candidate left, refuse at once
			// instead of falling through to the first installation.
			ref := domain.NoChainCandidateLeft(in.Role)
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return rank, sel, ref
		} else if shared.LevelBoundsIn(ctx).IsBounded() {
			ref := outsideSeatLevelsRefusal()
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return rank, sel, ref
		}
	}
	return rank, sel, nil
}

func (sel *launchSelection) takeChoice(choice *domain.ArbitrationChoice) {
	sel.Tool = choice.Model.Tool
	sel.Model = choice.Model.ID
	sel.Provider = strings.ToLower(strings.TrimSpace(choice.Model.Account))
	if choice.Model.ToolAccountID > 0 {
		id := choice.Model.ToolAccountID
		sel.AccountID = &id
	}
	if sel.effort == "" {
		sel.effort = choice.Model.Effort
	}
	if choice.Unavailable != "" {
		sel.levelReason = choice.Unavailable
	}
}

func (s *Service) launchPickModelForChosenTool(ctx context.Context, rc launchRefusalContext, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, usableInstallations []domain.Installation, rank int, sel launchSelection) (launchSelection, error) {
	if !project.ClientZDR && domain.IsToolOwnPick(sel.Model) {
		// "auto" and "default" leave the pick to the tool: Odea picks instead (a client
		// project refuses them below, as it always did).
		sel.Model = ""
	}
	if sel.Model == "" && domain.NeedsZDRModel(project, sel.Tool, sel.Model, snap.available, snap.ownerAccounts) {
		return s.launchPickZDRModel(ctx, rc, ownerUserID, project, snap, rank, sel)
	}
	if sel.Model == "" {
		if toolInsts := toolaccounts.InstallationsOfTool(usableInstallations, sel.Tool); toolaccounts.ToolDeclaresModels(toolInsts) {
			return s.launchPickDeclaredToolModel(ctx, ownerUserID, project, toolInsts, rank, sel)
		}
	}
	return sel, nil
}

func (s *Service) launchPickZDRModel(ctx context.Context, rc launchRefusalContext, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, rank int, sel launchSelection) (launchSelection, error) {
	pickRank := rank
	if pickRank == 0 {
		pickRank = domain.StandardRank
	}
	choice, err := s.accounts.PickForClient(ctx, toolaccounts.ClientPick{
		OwnerUserID: ownerUserID, Rank: pickRank, Installations: toolaccounts.InstallationsOfTool(snap.available, sel.Tool),
		Kind: "spawn", Project: project, ToolNamed: true,
	})
	if ref := asRefusal(err); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return sel, ref
	}
	if err != nil {
		return sel, err
	}
	sel.Model = choice.Model.ID
	if p := strings.ToLower(strings.TrimSpace(choice.Model.Account)); p != "" {
		sel.Provider = p
	}
	if choice.Model.ToolAccountID > 0 {
		id := choice.Model.ToolAccountID
		sel.AccountID = &id
	}
	if choice.Unavailable != "" {
		sel.levelReason = choice.Unavailable
	}
	return sel, nil
}

func (s *Service) launchPickDeclaredToolModel(ctx context.Context, ownerUserID int64, project domain.ProjectMarks, toolInsts []domain.Installation, rank int, sel launchSelection) (launchSelection, error) {
	// A tool named without a model never runs on its own default, which may be a max
	// model: Odea picks among the models of that tool, at the level asked or standard.
	pickRank := rank
	if pickRank == 0 {
		pickRank = domain.StandardRank
	}
	choice, err := s.accounts.ArbitrateForTool(ctx, ownerUserID, pickRank, toolInsts, project, "spawn")
	if err != nil {
		return sel, err
	}
	// No model Odea may pick (none, or only a max one nobody asked for): the tool keeps
	// its own choice, and the max-tier guardrail below judges it as before.
	if choice != nil && (domain.MaxGuardRank(choice.Model, pickRank) < domain.MaxRank || pickRank >= domain.MaxRank) {
		sel.Model = choice.Model.ID
		if p := strings.ToLower(strings.TrimSpace(choice.Model.Account)); p != "" {
			sel.Provider = p
		}
		if choice.Model.ToolAccountID > 0 {
			id := choice.Model.ToolAccountID
			sel.AccountID = &id
		}
		if sel.effort == "" {
			sel.effort = choice.Model.Effort
		}
		if choice.Unavailable != "" {
			sel.levelReason = choice.Unavailable
		}
	}
	return sel, nil
}
