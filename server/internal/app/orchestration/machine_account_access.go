package orchestration

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) recordObservedAccess(ctx context.Context, machineID int64, acc domain.ToolAccount, item ConnectorToolAccountInput, now time.Time) error {
	acc = domain.WithSubscriptionAccess(acc)
	if item.Deferred || acc.CredentialCustody == domain.CredentialCustodyOdeaManaged || acc.AccessMode == domain.AccessModeLocal {
		return nil
	}
	access := domain.ObservedMachineAccountAccess(acc, apiv3.NormalizeQuotaReadCode(item.ErrorCode), now)
	access.MachineID = machineID
	return s.stores.MachineAccess.UpsertMachineAccountAccess(ctx, access)
}

func (s *Service) checkAccountAccess(ctx context.Context, acc domain.ToolAccount, inst domain.Installation, machineID int64, machineName string) (*domain.Refusal, error) {
	observed, err := s.stores.MachineAccess.FindMachineAccountAccess(ctx, machineID, acc.ID)
	if err != nil {
		return nil, domain.ReadFailed(err)
	}
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, machineID)
	if err != nil {
		return nil, domain.ReadFailed(err)
	}
	declaration := domain.ReadCapabilities(acc.Capabilities).Machines[machineName]
	access := domain.EffectiveMachineAccountAccess(domain.MachineAccessFacts{
		Account:        acc,
		MachineAllowed: domain.MachineAllowedForAccount(acc, declaration, choices),
		MachineOnline:  true,
		Installations:  []domain.Installation{inst},
		Observed:       observed,
	})
	return domain.EvaluateLaunchAccess(domain.LaunchAccessRequest{
		Installation: inst,
		Account:      acc,
		Access:       access,
		MachineName:  machineName,
	}), nil
}

func boundInstallation(insts []domain.Installation, tool string, accountID int64) *domain.Installation {
	for i := range insts {
		if strings.EqualFold(insts[i].Tool, tool) && domain.InstallationBindsAccount(insts[i], accountID) {
			return &insts[i]
		}
	}
	return nil
}

// unboundAccountRefusal says why Odea made no link for a key it manages: no key, a
// machine set aside or a tool that takes none (#3296).
func (s *Service) unboundAccountRefusal(ctx context.Context, acc domain.ToolAccount, insts []domain.Installation, tool string, machineID int64, machineName string) (*domain.Refusal, error) {
	if acc.CredentialCustody == domain.CredentialCustodyOdeaManaged {
		for _, inst := range insts {
			if !servesTool(inst, tool) {
				continue
			}
			if ref, err := s.checkAccountAccess(ctx, acc, inst, machineID, machineName); ref != nil || err != nil {
				return ref, err
			}
		}
	}
	return domain.ExplicitAccountNotBoundRefusal(acc, machineName, tool), nil
}

func servesTool(inst domain.Installation, tool string) bool {
	return tool == "" || strings.EqualFold(inst.Tool, tool) || strings.EqualFold(domain.NormalizeToolAlias(inst.Tool), tool)
}
