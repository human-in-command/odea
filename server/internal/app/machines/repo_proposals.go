package machines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// ProposeRepositoryInput holds the parameters for POST /api/v3/projects/propose.
type ProposeRepositoryInput struct {
	Path    string
	Machine string
	Name    string
	Now     time.Time
}

// ProposeRepositoryResult holds the persisted outcome of a repository proposal.
type ProposeRepositoryResult struct {
	Status      domain.RepoProposalStatus
	MachineID   int64
	Machine     string
	OwnerUserID int64
	Key         string
	Path        string
	Name        string
	State       domain.RepoProposalState
	RequestedAt *time.Time
	Recorded    bool
}

// ProposeRepository validates and records an agent's proposal of a repository
// directory for owner approval. Proposals are never auto-approved, never
// overwrite confirmed or excluded decisions, and clear ignored_repositories on upsert.
func (s *Service) ProposeRepository(
	ctx context.Context,
	actor domain.Actor,
	in ProposeRepositoryInput,
) (ProposeRepositoryResult, error) {
	if ref := domain.ValidateProposeRepoActor(actor); ref != nil {
		return ProposeRepositoryResult{}, ref
	}
	isLiaison, err := s.stores.RepoProposals.IsLiaisonSession(ctx, actor.SessionID)
	if err != nil {
		return ProposeRepositoryResult{}, err
	}
	if isLiaison {
		return ProposeRepositoryResult{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Liaison sessions cannot propose repositories for approval.",
			"Call this endpoint from a personal agent session.",
		)
	}
	if _, ref := domain.ValidateProposedRepoPathSyntax(in.Path); ref != nil {
		return ProposeRepositoryResult{}, ref
	}

	target, err := s.resolveProposalTarget(ctx, actor.UserID, actor.MachineName, in.Machine)
	if err != nil {
		return ProposeRepositoryResult{}, err
	}
	choices, err := s.stores.RepoInventory.ListInventoryChoicesForMachines(ctx, []int64{target.MachineID})
	if err != nil {
		return ProposeRepositoryResult{}, err
	}
	confirmedRoots, existing := extractMachineProposalChoices(choices)

	canon, ref := domain.ValidateProposedRepoPath(in.Path, confirmedRoots)
	if ref != nil {
		return ProposeRepositoryResult{}, ref
	}
	displayName, reqNamePtr, ref := domain.ValidateProposedRepoName(in.Name, canon)
	if ref != nil {
		return ProposeRepositoryResult{}, ref
	}
	if existingChoice, ok := existing[canon]; ok {
		switch existingChoice.state {
		case "confirmed":
			return alreadyConfirmedProposalResult(target, canon, displayName, existingChoice.requestedName, existingChoice.requestedAt), nil
		case "excluded":
			return ProposeRepositoryResult{}, excludedRepositoryRefusal(canon, target.MachineName)
		}
	}
	return s.persistProposalChoice(ctx, actor, target, canon, displayName, reqNamePtr, in.Now.UTC())
}

func (s *Service) resolveProposalTarget(
	ctx context.Context,
	ownerUserID int64,
	actorMachine, requestedMachine string,
) (machinesports.ProposalMachineTarget, error) {
	machineName := strings.TrimSpace(requestedMachine)
	if machineName == "" {
		machineName = strings.TrimSpace(actorMachine)
	}
	if machineName == "" {
		return machinesports.ProposalMachineTarget{}, domain.NotFound(
			apiv3.CodeNoMachine,
			"No target machine was specified.",
			"Provide 'machine' or authenticate from an active machine session.",
		)
	}
	target, err := s.stores.RepoProposals.FindMachineByOwnerAndNameForProposal(ctx, ownerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return machinesports.ProposalMachineTarget{}, domain.NotFound(
				apiv3.CodeNoMachine,
				fmt.Sprintf("Machine %q was not found.", machineName),
				"Provide the name of an active machine you own.",
			)
		}
		return machinesports.ProposalMachineTarget{}, err
	}
	if target.IsOperator || target.IsInterface || target.Kind != "machine" {
		return machinesports.ProposalMachineTarget{}, domain.NotFound(
			apiv3.CodeNoMachine,
			fmt.Sprintf("Machine %q was not found.", machineName),
			"Provide the name of an active host machine you own.",
		)
	}
	if target.RetiredAt != nil {
		return machinesports.ProposalMachineTarget{}, domain.Conflict(
			apiv3.CodeMachineRetired,
			fmt.Sprintf("Machine %q has been retired.", target.MachineName),
			"Propose the repository on an active non-retired machine.",
		)
	}
	return target, nil
}

func (s *Service) persistProposalChoice(
	ctx context.Context,
	actor domain.Actor,
	target machinesports.ProposalMachineTarget,
	canon, displayName string,
	reqNamePtr *string,
	now time.Time,
) (ProposeRepositoryResult, error) {
	decidedBy := domain.TruncateRunes(domain.ActorAuthorLabel(actor), 100)
	up, err := s.stores.RepoProposals.UpsertProposedRepositoryChoice(ctx, target.MachineID, canon, reqNamePtr, now, decidedBy)
	if err != nil {
		return ProposeRepositoryResult{}, err
	}
	if !up.Updated {
		switch strings.ToLower(strings.TrimSpace(up.State)) {
		case "confirmed":
			var storedName string
			if up.RequestedName != nil {
				storedName = strings.TrimSpace(*up.RequestedName)
			}
			return alreadyConfirmedProposalResult(target, canon, displayName, storedName, up.RequestedAt), nil
		case "excluded":
			return ProposeRepositoryResult{}, excludedRepositoryRefusal(canon, target.MachineName)
		}
	}

	effectiveName := displayName
	if up.RequestedName != nil && strings.TrimSpace(*up.RequestedName) != "" {
		effectiveName = strings.TrimSpace(*up.RequestedName)
	}
	reqAt := up.RequestedAt
	if reqAt == nil {
		ts := now
		reqAt = &ts
	} else {
		ts := reqAt.UTC()
		reqAt = &ts
	}
	return ProposeRepositoryResult{
		Status:      domain.RepoProposalStatusPending,
		MachineID:   target.MachineID,
		Machine:     target.MachineName,
		OwnerUserID: target.OwnerUserID,
		Key:         canon,
		Path:        canon,
		Name:        effectiveName,
		State:       domain.RepoProposalStateDetected,
		RequestedAt: reqAt,
		Recorded:    true,
	}, nil
}

type existingRepoChoice struct {
	state         string
	requestedAt   *time.Time
	requestedName string
}

func extractMachineProposalChoices(rows []machinesports.RepoApprovalInventoryChoiceRow) ([]string, map[string]existingRepoChoice) {
	domainChoices := make([]domain.InventoryChoice, 0, len(rows))
	metaByKey := make(map[string]existingRepoChoice)
	for _, r := range rows {
		kind := strings.ToLower(strings.TrimSpace(r.Kind))
		st := strings.ToLower(strings.TrimSpace(r.State))
		if kind == "root" || kind == "repository" {
			domainChoices = append(domainChoices, domain.InventoryChoice{
				MachineID: r.MachineID,
				Kind:      kind,
				Key:       r.Key,
				State:     st,
				DecidedAt: r.DecidedAt,
			})
		}
		if kind == "repository" {
			if ck := domain.CanonicalRepoPathKey(r.Key); ck != "" {
				var reqName string
				if r.RequestedName != nil {
					reqName = strings.TrimSpace(*r.RequestedName)
				}
				metaByKey[ck] = existingRepoChoice{
					state:         st,
					requestedAt:   r.RequestedAt,
					requestedName: reqName,
				}
			}
		}
	}
	var confirmedRoots []string
	existing := make(map[string]existingRepoChoice)
	for _, c := range domain.CollapseChoiceSpellings(domainChoices) {
		switch c.Kind {
		case "root":
			if c.State == "confirmed" {
				confirmedRoots = append(confirmedRoots, c.Key)
			}
		case "repository":
			if ck := domain.CanonicalRepoPathKey(c.Key); ck != "" {
				m := metaByKey[ck]
				m.state = c.State
				existing[ck] = m
			}
		}
	}
	return confirmedRoots, existing
}

func alreadyConfirmedProposalResult(
	target machinesports.ProposalMachineTarget,
	canon, fallbackName, storedName string,
	reqAt *time.Time,
) ProposeRepositoryResult {
	name := fallbackName
	if storedName != "" {
		name = storedName
	}
	var outReqAt *time.Time
	if reqAt != nil && !reqAt.IsZero() {
		ts := reqAt.UTC()
		outReqAt = &ts
	}
	return ProposeRepositoryResult{
		Status:      domain.RepoProposalStatusAlreadyConfirmed,
		MachineID:   target.MachineID,
		Machine:     target.MachineName,
		OwnerUserID: target.OwnerUserID,
		Key:         canon,
		Path:        canon,
		Name:        name,
		State:       domain.RepoProposalStateConfirmed,
		RequestedAt: outReqAt,
		Recorded:    false,
	}
}

func excludedRepositoryRefusal(canon, machineName string) *domain.Refusal {
	return domain.Conflict(
		apiv3.CodeRepositoryExcluded,
		fmt.Sprintf("Repository %q is excluded on machine %q.", canon, machineName),
		"Ask the owner to reconsider or re-enable this repository in the Machines view.",
	)
}
