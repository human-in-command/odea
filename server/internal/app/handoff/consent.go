package handoff

// Handoffs: the owner's consent a successor waits for (#2087).

import (
	"context"
	"fmt"
	"strings"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

// handoffConsentRefusal refuses the successor's tool while it waits for the
// consent of the machine's owner, by the rule a launch applies; nil when it may
// be launched. A note deposit and an emergency relaunch both ask it of the setup
// they are about to launch, a fallback on the stored one included (#2087).
func (s *Service) handoffConsentRefusal(ctx context.Context, actorKind domain.ActorKind, sess domain.SessionDetail, tool string) (*domain.Refusal, error) {
	if sess.OwnerUserID <= 0 || sess.MachineID <= 0 || strings.TrimSpace(tool) == "" {
		return nil, nil
	}
	installations, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return nil, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, sess.MachineID)
	if err != nil {
		return nil, domain.ReadFailed(fmt.Errorf("list inventory choices for machine %d: %w", sess.MachineID, err))
	}
	declared, available, _ := orchestrationapp.FilterAvailableInstallations(installations, choices)
	if orchestrationapp.MatchInstalledTool(tool, domain.NormalizeToolAlias(tool), available) != nil {
		return nil, nil
	}
	if inst := orchestrationapp.ConsentBlockedInstallation(tool, declared, choices); inst != nil {
		return domain.ConsentRequiredRefusal(actorKind, sess.MachineName, inst.Tool), nil
	}
	return nil, nil
}

// depositConsentRefusal tells the one that deposits the note what the refusal
// means for it: a refused deposit stores nothing, so the note is still theirs to
// deposit once the consent is given.
func depositConsentRefusal(ref *domain.Refusal, actorKind domain.ActorKind) *domain.Refusal {
	if actorKind == domain.ActorSession {
		ref.WhatToDo = "Only the human owner can give it, on the Machines page. Keep working; once it is given, run odea handoff-note again with your note: a refused deposit stores nothing."
	} else {
		ref.WhatToDo = "Give it on the Machines page, then deposit the note again: a refused deposit stores nothing."
	}
	return ref
}
