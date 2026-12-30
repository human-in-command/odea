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
	access := domain.EffectiveMachineAccountAccess(domain.MachineAccessFacts{
		Account:        acc,
		MachineAllowed: true,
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
