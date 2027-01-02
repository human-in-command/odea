package launch

import (
	"context"
	"encoding/json"
	"strings"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

// claimMachineActions claims the machine's pending actions, then rejects any queued
// launch whose subscription was suspended after it was queued (#121): the connector
// never receives it, and the refusal is echoed in the launch threads like any other
// rejected spawn (ReportActionResult posts launch_failed).
func (s *Service) claimMachineActions(ctx context.Context, actor domain.Actor, limit int) ([]domain.Action, error) {
	actions, err := s.stores.Actions.ClaimPendingActionsForMachine(ctx, actor.MachineID, limit)
	if err != nil || len(actions) == 0 {
		return actions, err
	}
	kept := s.rejectSuspendedSpawns(ctx, actor, actions)
	for index := range kept {
		kept[index] = kept[index].WithOriginFor(actor)
	}
	return kept, nil
}

func (s *Service) rejectSuspendedSpawns(ctx context.Context, actor domain.Actor, actions []domain.Action) []domain.Action {
	hasSpawn := false
	for _, a := range actions {
		if toolaccounts.IsSpawnActionType(a.Type) {
			hasSpawn = true
			break
		}
	}
	// A machine actor carries its owner: the suspensions to apply are theirs.
	if !hasSpawn || actor.UserID <= 0 {
		return actions
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		s.warnSuspensionCheck("tool accounts lookup failed", err)
		return actions
	}
	hasSuspended := domain.ReadSuspensions(accounts).Any()
	endedChecker, hasEndedCheck := s.stores.ToolAccounts.(interface {
		IsToolAccountEnded(context.Context, int64) (bool, error)
	})
	if !hasSuspended && !hasEndedCheck {
		return actions
	}
	var insts []domain.Installation
	if hasSuspended {
		insts, err = s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
		if err != nil {
			s.warnSuspensionCheck("installations lookup failed", err)
			return actions
		}
	}

	kept := make([]domain.Action, 0, len(actions))
	for _, a := range actions {
		if !toolaccounts.IsSpawnActionType(a.Type) {
			kept = append(kept, a)
			continue
		}
		var ref *domain.Refusal
		if a.TargetToolAccountID != nil && hasEndedCheck {
			if ended, endErr := endedChecker.IsToolAccountEnded(ctx, *a.TargetToolAccountID); endErr == nil && ended {
				var params struct {
					Tool string `json:"tool"`
				}
				if len(a.Parameters) > 0 {
					_ = json.Unmarshal(a.Parameters, &params)
				}
				ref = domain.EndedRefusal("", "", params.Tool)
			}
		}
		if ref == nil && hasSuspended {
			ref = suspendedSpawnRefusal(a, insts, accounts)
		}
		if ref == nil {
			kept = append(kept, a)
			continue
		}
		if _, rErr := s.ReportActionResult(ctx, actor, a.ID, suspendedSpawnRejection(ref)); rErr != nil {
			// Not rejected: hand the action over rather than lose it.
			s.warnSuspensionCheck("rejecting a suspended spawn failed", rErr)
			kept = append(kept, a)
		}
	}
	return kept
}

func suspendedSpawnRejection(ref *domain.Refusal) ActionResultInput {
	return ActionResultInput{State: domain.ActionStateRejected, Detail: ref.Why + " " + ref.WhatToDo}
}

// suspendedSpawnRefusal judges a queued spawn against the current suspensions: the
// account it runs on when it names one, else its target installation, else the tool
// named in its parameters.
func suspendedSpawnRefusal(a domain.Action, insts []domain.Installation, accounts []domain.ToolAccount) *domain.Refusal {
	var params struct {
		Tool string `json:"tool"`
	}
	if len(a.Parameters) > 0 {
		_ = json.Unmarshal(a.Parameters, &params)
	}
	if a.TargetToolAccountID != nil {
		if ref, known := domain.CheckAccountNotSuspended(*a.TargetToolAccountID, params.Tool, accounts); known {
			return ref
		}
	}
	if a.TargetInstallationID != nil {
		for _, inst := range insts {
			if inst.ID == *a.TargetInstallationID {
				if ref := domain.CheckUnnamedAccountNotSuspended(inst, accounts); ref != nil {
					return ref
				}
				break
			}
		}
	}
	if tool := strings.TrimSpace(params.Tool); tool != "" {
		return domain.CheckToolNotSuspended(tool, insts, accounts)
	}
	return nil
}

func (s *Service) warnSuspensionCheck(msg string, err error) {
	if s.logger != nil {
		s.logger.Warn("spawn suspension check: "+msg, "error", err)
	}
}
