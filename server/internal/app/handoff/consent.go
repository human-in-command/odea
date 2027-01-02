package handoff

import (
	"context"
	"fmt"
	"strings"

	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// handoffSetupRefusal applies a launch's consent and major version rules to the successor (#2087): a note
// deposit and an emergency relaunch both ask it of the setup about to be launched, a stored fallback included.
func (s *Service) handoffSetupRefusal(ctx context.Context, actorKind domain.ActorKind, sess domain.SessionDetail, tool string) (string, *domain.Refusal, error) {
	if sess.OwnerUserID <= 0 || sess.MachineID <= 0 || strings.TrimSpace(tool) == "" {
		return "", nil, nil
	}
	installations, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return "", nil, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if err != nil {
		return "", nil, domain.ReadFailed(fmt.Errorf("list inventory choices for machine %d: %w", sess.MachineID, err))
	}
	declared, available, _ := toolaccountsapp.FilterAvailableInstallations(installations, choices)
	if inst := toolaccountsapp.MatchInstalledTool(tool, domain.NormalizeToolAlias(tool), available); inst != nil {
		if domain.InstallationAwaitsMajorConfirmation(*inst) {
			return "", domain.HandoffUntestedMajorRefusal(*inst, sess.MachineName), nil
		}
		return strings.TrimSpace(inst.VersionMajor), nil, nil
	}
	if inst := toolaccountsapp.ConsentBlockedInstallation(tool, declared, choices); inst != nil {
		return "", domain.ConsentRequiredRefusal(actorKind, sess.MachineName, inst.Tool), nil
	}
	return "", nil, nil
}

// A refused deposit stores nothing: the note is still the caller's to deposit once the refusal is lifted.
func depositRefusal(ref *domain.Refusal, actorKind domain.ActorKind) *domain.Refusal {
	if ref.Code == apiv3.CodeUntestedMajorVersion {
		ref.WhatToDo = "Launch a session with it once using --confirm-untested-version, then deposit the note again: a refused deposit stores nothing."
	} else if actorKind == domain.ActorSession {
		ref.WhatToDo = "Only the human owner can give it, on the Machines page. Keep working; once it is given, run odea handoff-note again with your note: a refused deposit stores nothing."
	} else {
		ref.WhatToDo = "Give it on the Machines page, then deposit the note again: a refused deposit stores nothing."
	}
	return ref
}
