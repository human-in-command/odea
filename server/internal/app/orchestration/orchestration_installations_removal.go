package orchestration

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// UpsertConnectorInstallations persists machine tool installations with SemVer
// compatibility evaluation and optional tool account binding.
func (s *Service) UpsertConnectorInstallations(ctx context.Context, actor domain.Actor, items []InstallationItemInput) ([]domain.Installation, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may report installations.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	now := s.clock.Now().UTC()
	return s.upsertConnectorInstallationsTx(ctx, actor, items, now)
}

func (s *Service) upsertConnectorInstallationsTx(ctx context.Context, actor domain.Actor, items []InstallationItemInput, now time.Time) ([]domain.Installation, error) {
	out := make([]domain.Installation, 0, len(items))
	var configChanged bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		saved, changed, txErr := s.upsertConnectorInstallationsInTx(txCtx, actor, items, now)
		out = saved
		configChanged = changed
		return txErr
	})
	if err != nil {
		return nil, err
	}
	if configChanged {
		s.NotifyMachineConfigChanged(ctx, actor.MachineID)
	}
	return out, nil
}

func (s *Service) upsertConnectorInstallationsInTx(txCtx context.Context, actor domain.Actor, items []InstallationItemInput, now time.Time) ([]domain.Installation, bool, error) {
	out := make([]domain.Installation, 0, len(items))
	var installedTools []string
	for _, item := range items {
		tool := strings.TrimSpace(item.Tool)
		if tool == "" {
			return nil, false, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Each installation must specify a non-empty tool name.",
				"Provide 'tool' for every installation entry.",
				apiv3.FieldProblem{Name: "tool", Problem: "required"},
			)
		}
		if !itemStateAbsent(item) {
			installedTools = append(installedTools, tool)
		}
		accID, instAccounts, err := s.resolveInstallationAccountsInTx(txCtx, actor, item, tool, now)
		if err != nil {
			return nil, false, err
		}
		saved, err := s.upsertSingleInstallationInTx(txCtx, actor, item, tool, accID, instAccounts, now)
		if err != nil {
			return nil, false, err
		}
		if err := s.reconcileInstallationProviders(txCtx, actor.UserID, item, tool, now); err != nil {
			return nil, false, err
		}
		out = append(out, saved)
	}
	changed, err := s.resetRemovedInstalledToolsInTx(txCtx, actor.MachineID, installedTools, now)
	if err != nil {
		return nil, false, err
	}
	return out, changed, nil
}

func itemStateAbsent(item InstallationItemInput) bool {
	raw, ok := item.Capabilities["state"]
	if !ok {
		return false
	}
	var st string
	if json.Unmarshal(raw, &st) != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(st), "absent")
}

func (s *Service) resetRemovedInstalledToolsInTx(txCtx context.Context, machineID int64, installedTools []string, now time.Time) (bool, error) {
	if machineID <= 0 || len(installedTools) == 0 || s.stores.ConnectorConfig == nil {
		return false, nil
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(txCtx, machineID)
	if err != nil {
		return false, err
	}
	reset := domain.ReinstalledRemovedTools(choices, installedTools)
	for _, key := range reset {
		if _, err := s.stores.ConnectorConfig.UpsertInventoryChoice(txCtx, domain.InventoryChoice{
			MachineID: machineID,
			Kind:      "tool",
			Key:       key,
			State:     "detected",
			DecidedAt: now,
			DecidedBy: "connector",
		}); err != nil {
			return false, err
		}
	}
	return len(reset) > 0, nil
}
