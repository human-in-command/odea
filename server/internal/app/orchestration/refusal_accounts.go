package orchestration

// Which account a refusal of credit, a failure or a success concerns. When nothing
// says which of several accounts it was, none is picked: it is kept on each of them
// (domain/shared_refusal.go).

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"odea/server/internal/domain"
)

type concernedAccounts struct {
	accounts []domain.ToolAccount
	// shared: it concerns one of them, and nothing says which.
	shared bool
	model  string
}

func (c concernedAccounts) providerOf(accountID int64) string {
	for _, acc := range c.accounts {
		if acc.ID == accountID {
			return acc.Provider
		}
	}
	return ""
}

// quotaOf is the quota of acc this concerns, "" for the whole account.
func (c concernedAccounts) quotaOf(acc domain.ToolAccount) string {
	return domain.KnownQuotaKey(acc.Provider, c.model)
}

func oneAccount(acc domain.ToolAccount) concernedAccounts {
	return concernedAccounts{accounts: []domain.ToolAccount{acc}}
}

func anyAccountOf(accounts []domain.ToolAccount) concernedAccounts {
	return concernedAccounts{accounts: accounts, shared: len(accounts) > 1}
}

func (c concernedAccounts) free() []domain.ToolAccount {
	var out []domain.ToolAccount
	for _, acc := range c.accounts {
		if domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree {
			out = append(out, acc)
		}
	}
	return out
}

func (c concernedAccounts) has(accountID int64) bool {
	for _, acc := range c.accounts {
		if acc.ID == accountID {
			return true
		}
	}
	return false
}

// outOfCreditAccounts finds the accounts an out-of-credit report concerns:
//  1. the account of the session it names;
//  2. otherwise the accounts of the provider the reporting machine's installations
//     hold, those of the reported tool first;
//  3. otherwise the owner's account of the provider that an active machine holds,
//     else an unbound one, else a default account created for it.
//
// A failed read chooses no account.
func (s *Service) outOfCreditAccounts(ctx context.Context, actor domain.Actor, prov string, in OutOfCreditInput) (concernedAccounts, error) {
	bound, err := s.machineBoundAccounts(ctx, actor, prov, in)
	if err != nil || len(bound.accounts) > 0 {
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
		return concernedAccounts{}, err
	}
	return oneAccount(acc), nil
}

// machineBoundAccounts are the accounts the reporting machine's installations hold;
// none when the machine is unknown or retired.
func (s *Service) machineBoundAccounts(ctx context.Context, actor domain.Actor, prov string, in OutOfCreditInput) (concernedAccounts, error) {
	none := concernedAccounts{}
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
			facts := creditFactsOf(sess)
			if acc, ok := knownAccount(facts, prov, insts, accounts); ok && strings.EqualFold(strings.TrimSpace(acc.Provider), prov) {
				return oneAccount(acc), nil
			}
			if strings.TrimSpace(tool) == "" {
				tool = facts.Tool
			}
		}
	}
	return anyAccountOf(domain.PossibleRefusalAccounts(prov, tool, insts, accounts)), nil
}

// resolveActionAccounts finds the account an action ran on, sess being its session
// when it is known: the one the action names, else the session's or its
// installation's when only one is possible, else every possible one. None when the
// provider itself is unknown, an error when an account could not be read.
func (s *Service) resolveActionAccounts(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	sess *domain.SessionDetail,
) (concernedAccounts, error) {
	none := concernedAccounts{}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, ownerUserID)
	if err != nil || len(accounts) == 0 {
		return none, err
	}
	var params struct {
		Tool     string `json:"tool"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
	}
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
	}
	// A running session may have changed model since its launch.
	model := params.Model
	if sess != nil && !domain.IsToolOwnPick(sess.Model) {
		model = sess.Model
	}
	ran := func(c concernedAccounts) concernedAccounts {
		c.model = model
		return c
	}
	if id := act.TargetToolAccountID; id != nil {
		for _, acc := range accounts {
			if acc.ID == *id {
				return ran(oneAccount(acc)), nil
			}
		}
	}
	var insts []domain.Installation
	if machineID > 0 {
		if insts, err = s.stores.Installations.ListInstallationsByMachine(ctx, machineID); err != nil {
			return none, err
		}
	}
	facts := domain.CreditSession{MachineID: machineID}
	if sess != nil {
		facts = creditFactsOf(*sess)
	}
	facts.Model = params.Model
	if act.TargetInstallationID != nil && *act.TargetInstallationID > 0 {
		facts.InstallationID = act.TargetInstallationID
	}
	if strings.TrimSpace(params.Tool) != "" {
		facts.Tool = params.Tool
	}
	prov := strings.ToLower(strings.TrimSpace(params.Provider))
	if prov == "" {
		prov = domain.SessionCreditProvider(facts, insts, accounts)
	}
	if acc, ok := knownAccount(facts, prov, insts, accounts); ok {
		return ran(oneAccount(acc)), nil
	}
	if prov == "" {
		return none, nil
	}
	return ran(anyAccountOf(possibleActionAccounts(facts, prov, insts, accounts))), nil
}

// possibleActionAccounts are the accounts of prov on the installation of the action,
// else on its machine, else all the owner's.
func possibleActionAccounts(facts domain.CreditSession, prov string, insts []domain.Installation, accounts []domain.ToolAccount) []domain.ToolAccount {
	if facts.InstallationID != nil {
		for _, inst := range insts {
			if inst.ID != *facts.InstallationID {
				continue
			}
			if out := domain.PossibleRefusalAccounts(prov, "", []domain.Installation{inst}, accounts); len(out) > 0 {
				return out
			}
		}
	}
	if out := domain.PossibleRefusalAccounts(prov, facts.Tool, insts, accounts); len(out) > 0 {
		return out
	}
	var out []domain.ToolAccount
	for _, acc := range accounts {
		if strings.EqualFold(strings.TrimSpace(acc.Provider), prov) {
			out = append(out, acc)
		}
	}
	return out
}

func creditFactsOf(sess domain.SessionDetail) domain.CreditSession {
	return domain.CreditSession{
		ToolAccountID:  sess.ToolAccountID,
		InstallationID: sess.InstallationID,
		MachineID:      sess.MachineID,
		Tool:           domain.InferSessionTool(sess.Adapter, sess.AgentType),
		Model:          sess.Model,
	}
}

func knownAccount(facts domain.CreditSession, prov string, insts []domain.Installation, accounts []domain.ToolAccount) (domain.ToolAccount, bool) {
	known := domain.ResolveSessionCreditAccount(facts, prov, insts, accounts)
	for _, acc := range accounts {
		if known.Basis == domain.CreditBasisAccount && acc.ID == known.AccountID {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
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
	return s.saveAccountCapabilities(ctx, acc, acc.Capabilities)
}

// liftSharedRefusals clears from an account the refusals that may be another's, once
// a reading of its own taken at readAt says more than they do. It reports whether
// there was one, and returns the account as it is then.
func (s *Service) liftSharedRefusals(ctx context.Context, actor domain.Actor, acc domain.ToolAccount, readAt, now time.Time) (domain.ToolAccount, bool, error) {
	lifted := domain.LiftableSharedRefusals(acc.Capabilities, readAt)
	if len(lifted) == 0 {
		return acc, false, nil
	}
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, actor.UserID)
	if err != nil {
		return acc, false, err
	}
	for _, w := range quotas {
		if w.ToolAccountID != acc.ID || !domain.IsSharedRefusalWindow(w, lifted) {
			continue
		}
		w = clearedWindow(w, domain.QuotaReliabilityObserved, actor.MachineName, now)
		w.Unattributed = true
		if _, err := s.stores.Quotas.UpsertQuota(ctx, actor.UserID, w); err != nil {
			return acc, false, err
		}
	}
	acc.Capabilities = domain.LiftSharedRefusals(acc.Capabilities, readAt)
	return acc, true, s.saveAccountCapabilities(ctx, acc, acc.Capabilities)
}

func readsAShare(quotas []ConnectorToolAccountQuotaInput) bool {
	for _, q := range quotas {
		if q.Utilization != nil {
			return true
		}
	}
	return false
}

func (s *Service) saveAccountCapabilities(ctx context.Context, acc domain.ToolAccount, caps []byte) error {
	_, err := s.stores.ToolAccounts.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID:  acc.OwnerUserID,
		Provider:     acc.Provider,
		Label:        acc.Label,
		Type:         acc.Type,
		Capabilities: caps,
		Key:          acc.Key,
	})
	return err
}
