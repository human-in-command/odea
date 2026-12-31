package toolaccounts

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
)

type ConcernedAccounts struct {
	Accounts []domain.ToolAccount
	// shared: it concerns one of them, and nothing says which.
	Shared bool
	Model  string
}

func (c ConcernedAccounts) ProviderOf(accountID int64) string {
	for _, acc := range c.Accounts {
		if acc.ID == accountID {
			return acc.Provider
		}
	}
	return ""
}

// quotaOf is the quota of acc this concerns, "" for the whole account.
func (c ConcernedAccounts) QuotaOf(acc domain.ToolAccount) string {
	return domain.KnownQuotaKey(acc.Provider, c.Model)
}

func OneAccount(acc domain.ToolAccount) ConcernedAccounts {
	return ConcernedAccounts{Accounts: []domain.ToolAccount{acc}}
}

func AnyAccountOf(accounts []domain.ToolAccount) ConcernedAccounts {
	return ConcernedAccounts{Accounts: accounts, Shared: len(accounts) > 1}
}

func (c ConcernedAccounts) Free() []domain.ToolAccount {
	var out []domain.ToolAccount
	for _, acc := range c.Accounts {
		if domain.EffectiveAccountBillingTier(acc) == domain.BillingTierFree {
			out = append(out, acc)
		}
	}
	return out
}

func (c ConcernedAccounts) Has(accountID int64) bool {
	for _, acc := range c.Accounts {
		if acc.ID == accountID {
			return true
		}
	}
	return false
}

// resolveActionAccounts finds the account an action ran on, sess being its session
// when it is known: the one the action names, else the session's or its
// installation's when only one is possible, else every possible one. None when the
// provider itself is unknown, an error when an account could not be read.
func (s *Service) ResolveActionAccounts(
	ctx context.Context,
	ownerUserID, machineID int64,
	act domain.Action,
	sess *domain.SessionDetail,
) (ConcernedAccounts, error) {
	none := ConcernedAccounts{}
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
	ran := func(c ConcernedAccounts) ConcernedAccounts {
		c.Model = model
		return c
	}
	if id := act.TargetToolAccountID; id != nil {
		for _, acc := range accounts {
			if acc.ID == *id {
				return ran(OneAccount(acc)), nil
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
		facts = CreditFactsOf(*sess)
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
	if acc, ok := KnownAccount(facts, prov, insts, accounts); ok {
		return ran(OneAccount(acc)), nil
	}
	if prov == "" {
		return none, nil
	}
	return ran(AnyAccountOf(possibleActionAccounts(facts, prov, insts, accounts))), nil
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

func CreditFactsOf(sess domain.SessionDetail) domain.CreditSession {
	return domain.CreditSession{
		ToolAccountID:  sess.ToolAccountID,
		InstallationID: sess.InstallationID,
		MachineID:      sess.MachineID,
		Tool:           domain.InferSessionTool(sess.Adapter, sess.AgentType),
		Model:          sess.Model,
	}
}

func KnownAccount(facts domain.CreditSession, prov string, insts []domain.Installation, accounts []domain.ToolAccount) (domain.ToolAccount, bool) {
	known := domain.ResolveSessionCreditAccount(facts, prov, insts, accounts)
	for _, acc := range accounts {
		if known.Basis == domain.CreditBasisAccount && acc.ID == known.AccountID {
			return acc, true
		}
	}
	return domain.ToolAccount{}, false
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
	return acc, true, s.SaveAccountCapabilities(ctx, acc, acc.Capabilities)
}

func readsAShare(quotas []ConnectorToolAccountQuotaInput) bool {
	for _, q := range quotas {
		if q.Utilization != nil {
			return true
		}
	}
	return false
}

func (s *Service) SaveAccountCapabilities(ctx context.Context, acc domain.ToolAccount, caps []byte) error {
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
