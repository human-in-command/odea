package launch

// Which account a refusal of credit, a failure or a success concerns. When nothing
// says which of several accounts it was, none is picked: it is kept on each of them
// (domain/shared_refusal.go).

import (
	"context"
	"errors"
	"strings"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

// outOfCreditAccounts finds the accounts an out-of-credit report concerns:
//  1. the account of the session it names;
//  2. otherwise the accounts of the provider the reporting machine's installations
//     hold, those of the reported tool first;
//  3. otherwise the owner's account of the provider that an active machine holds,
//     else an unbound one, else a default account created for it.
//
// A failed read chooses no account.
func (s *Service) outOfCreditAccounts(ctx context.Context, actor domain.Actor, prov string, in OutOfCreditInput) (toolaccounts.ConcernedAccounts, error) {
	bound, err := s.machineBoundAccounts(ctx, actor, prov, in)
	if err != nil || len(bound.Accounts) > 0 {
		return bound, err
	}
	acc, err := s.stores.ToolAccounts.GetToolAccountByOwnerAndProvider(ctx, actor.UserID, prov)
	if errors.Is(err, domain.ErrNotFound) {
		acc, err = s.stores.ToolAccounts.UpsertToolAccount(ctx, domain.ToolAccount{
			OwnerUserID: actor.UserID,
			Provider:    prov,
			Label:       prov,
			Type:        "subscription",
			Key:         prov + ":default",
		})
	}
	if err != nil {
		return toolaccounts.ConcernedAccounts{}, err
	}
	return toolaccounts.OneAccount(acc), nil
}

// machineBoundAccounts are the accounts the reporting machine's installations hold;
// none when the machine is unknown or retired.
func (s *Service) machineBoundAccounts(ctx context.Context, actor domain.Actor, prov string, in OutOfCreditInput) (toolaccounts.ConcernedAccounts, error) {
	none := toolaccounts.ConcernedAccounts{}
	_, retired, err := s.stores.ToolConnections.GetMachineOwnership(ctx, actor.MachineID)
	if errors.Is(err, domain.ErrNotFound) {
		return none, nil
	}
	if err != nil || retired {
		return none, err
	}
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
	if err != nil || len(insts) == 0 {
		return none, err
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, actor.UserID)
	if err != nil {
		return none, err
	}
	tool := in.Tool
	if in.SessionID != nil && *in.SessionID > 0 {
		sess, err := s.sessions.GetSessionByID(ctx, *in.SessionID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return none, err
		}
		if err == nil && sess.MachineID == actor.MachineID {
			facts := toolaccounts.CreditFactsOf(sess)
			if acc, ok := toolaccounts.KnownAccount(facts, prov, insts, accounts); ok && strings.EqualFold(strings.TrimSpace(acc.Provider), prov) {
				return toolaccounts.OneAccount(acc), nil
			}
			if strings.TrimSpace(tool) == "" {
				tool = facts.Tool
			}
		}
	}
	return toolaccounts.AnyAccountOf(domain.PossibleRefusalAccounts(prov, tool, insts, accounts)), nil
}

// recordRefusalOnAccount writes one refusal on one account: its full window and, for
// a free account, its pause.
func (s *Service) recordRefusalOnAccount(
	ctx context.Context,
	actor domain.Actor,
	acc domain.ToolAccount,
	shared bool,
	window domain.QuotaWindow,
	quota, reason string,
	stated *time.Time,
) error {
	if _, err := s.stores.Quotas.UpsertQuota(ctx, actor.UserID, window); err != nil {
		return err
	}
	if shared {
		acc.Capabilities = domain.MarkSharedRefusal(acc.Capabilities, domain.SharedRefusal{
			At: window.MeasuredAt, Until: *window.ResetsAt, Credit: true,
		})
	}
	// A pause written since the report is newer than it.
	prev := domain.ReadAccountBackoff(acc.Capabilities, quota)
	paused := prev == nil || !prev.At.After(window.MeasuredAt)
	if paused && domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree {
		return s.recordFreeAccountBackoffInTx(ctx, acc, shared, quota, reason, stated, window.MeasuredAt)
	}
	if !shared {
		return nil
	}
	return s.accounts.SaveAccountCapabilities(ctx, acc, acc.Capabilities)
}
