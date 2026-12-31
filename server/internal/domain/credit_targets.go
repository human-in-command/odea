package domain

import (
	"strings"
	"time"
)

// Where a session of the failover may go, account by account. Another account of
// the provider the session leaves is a subscription like any other: it is judged on
// its own credit and takes its own place in the choice.

// CreditTargets holds the accounts and installations of one machine a session may
// be switched to.
type CreditTargets struct {
	// Accounts are the accounts the choice is made on.
	Accounts []ToolAccount
	// Installations are the machine's, without the links to the accounts left out.
	// The ones Serves refuses stay: which models the others declare is read among all.
	Installations []Installation

	// out are the providers no account of which can take the session.
	out map[string]bool
	// partial are the providers that keep some accounts and lose others.
	partial map[string]bool
	// excluded are the accounts that cannot take the session.
	excluded map[int64]bool
	// excludedQuotas are the quotas one account refuses, each with its provider.
	excludedQuotas map[quotaPoolKey]string
	// failing are the installations every launch of which fails.
	failing map[int64]bool
}

type quotaPoolKey struct {
	accountID int64
	quotaKey  string
	sublimit  string
}

// NewCreditTargets keeps, on one machine, what can take a session judged on source.
func NewCreditTargets(accounts []ToolAccount, machine []Installation, source SessionCreditAccount, sourceScopes []string, cause UnavailableCause, tried []TriedAttempt, board CreditBoard, now time.Time) CreditTargets {
	machine = WithoutEndedInstallations(machine, accounts)
	accounts = WithoutEndedAccounts(accounts)
	targets := CreditTargets{
		out:            make(map[string]bool),
		partial:        make(map[string]bool),
		excluded:       make(map[int64]bool),
		excludedQuotas: make(map[quotaPoolKey]string),
		failing:        make(map[int64]bool),
	}
	sourceProv := canonicalProvider(source.Provider)
	if source.Basis != CreditBasisAccount {
		targets.out[sourceProv] = true
	}
	left := targets.applyTriedAttempts(accounts, tried)
	total, failing := targets.excludeUnavailableAccounts(accounts, source, nonEmptyScopes(sourceScopes), cause, left, board, now)
	for prov, state := range board.byProvider {
		// Failures no account explains: any of them may be the one that fails.
		if state.Failing && !failing[prov] {
			targets.out[prov] = true
		}
	}
	targets.keepReachable(accounts, machine, total)
	for _, acc := range accounts {
		// A provider that is out keeps its accounts: what the arbiter says of the
		// other providers depends on which ones the owner has.
		if targets.out[canonicalProvider(acc.Provider)] || !targets.excluded[acc.ID] {
			targets.Accounts = append(targets.Accounts, acc)
		}
	}
	for _, inst := range machine {
		targets.failing[inst.ID] = targets.onlyFailingAccounts(inst, accounts, board)
		targets.Installations = append(targets.Installations, targets.withoutExcluded(inst))
	}
	return targets
}

func (t *CreditTargets) applyTriedAttempts(accounts []ToolAccount, tried []TriedAttempt) map[int64]bool {
	byID := indexToolAccounts(accounts)
	left := make(map[int64]bool)
	for _, a := range tried {
		if a.Model == "" {
			left[a.Account] = true
			continue
		}
		if acc, ok := byID[a.Account]; ok {
			t.excludeQuota(a.Account, acc.Provider, ResolveModelQuotaPool(acc.Provider, "", a.Model))
		}
	}
	return left
}

func (t *CreditTargets) excludeUnavailableAccounts(
	accounts []ToolAccount,
	source SessionCreditAccount,
	nonEmptySource []string,
	cause UnavailableCause,
	left map[int64]bool,
	board CreditBoard,
	now time.Time,
) (map[string]int, map[string]bool) {
	sourceProv := canonicalProvider(source.Provider)
	scopedSource := source.Basis == CreditBasisAccount &&
		(cause == UnavailableCauseExhausted || cause == UnavailableCauseTurnCut) &&
		len(nonEmptySource) > 0
	suspensions := ReadSuspensions(accounts)
	total, failing := make(map[string]int), make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		total[prov]++
		fails := board.byAccount[acc.ID].Failing
		failing[prov] = failing[prov] || fails
		// Beside the account the session leaves, only one Odea may pick by itself
		// counts: otherwise it would keep the healthy ones of its provider out.
		setAside := prov == sourceProv && (acc.ManualOnly || BillsAtZero(acc) || left[acc.ID] || accountQuotaPaused(acc, nil, now))
		if prov == sourceProv {
			for _, quota := range PauseKeys(acc.Capabilities)[1:] {
				if accountQuotaPaused(acc, []string{quota}, now) {
					t.excludeQuota(acc.ID, acc.Provider, ModelQuotaPool{QuotaKey: quota})
				}
			}
		}
		leavingSource := source.Basis == CreditBasisAccount && acc.ID == source.AccountID
		if (leavingSource && !scopedSource) || fails || suspensions.Account(acc.ID) || setAside {
			t.excluded[acc.ID] = true
		} else if leavingSource && scopedSource {
			for _, scope := range nonEmptySource {
				t.excludeQuota(acc.ID, acc.Provider, QuotaPoolOfScope(acc.Provider, scope))
			}
		}
	}
	return total, failing
}

// keepReachable sorts the providers that lose an account: the accounts they keep
// must be linked on this machine, and a provider that keeps none is out.
func (t *CreditTargets) keepReachable(accounts []ToolAccount, machine []Installation, total map[string]int) {
	linked := make(map[int64]bool)
	for _, inst := range machine {
		for _, id := range linkedAccountIDs(inst) {
			linked[id] = true
		}
	}
	lost, left := make(map[string]int), make(map[string]int)
	for _, acc := range accounts {
		if t.excluded[acc.ID] {
			lost[canonicalProvider(acc.Provider)]++
		}
	}
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if lost[prov] == 0 || lost[prov] == total[prov] || t.excluded[acc.ID] {
			continue
		}
		if !linked[acc.ID] {
			t.excluded[acc.ID] = true
			continue
		}
		left[prov]++
	}
	for prov, n := range lost {
		switch {
		case n == 0 || t.out[prov]:
		case left[prov] == 0:
			t.out[prov] = true
		default:
			t.partial[prov] = true
		}
	}
}

// onlyFailingAccounts reports whether launches fail on everything an installation
// draws on.
func (t *CreditTargets) onlyFailingAccounts(inst Installation, accounts []ToolAccount, board CreditBoard) bool {
	byID := indexToolAccounts(accounts)
	checked := false
	for _, id := range linkedAccountIDs(inst) {
		acc, ok := byID[id]
		if !ok || canonicalProvider(acc.Provider) == "" {
			continue
		}
		checked = true
		prov := canonicalProvider(acc.Provider)
		unexplained := board.byProvider[prov].Failing && t.out[prov] && !t.excluded[id]
		if !board.byAccount[id].Failing && !unexplained {
			return false
		}
	}
	return checked || board.byProvider[InstallationProvider(inst, accounts)].Failing
}

// withoutExcluded drops the links of an installation to the accounts its provider
// loses. An installation with no other link keeps them: Serves answers for it.
func (t *CreditTargets) withoutExcluded(inst Installation) Installation {
	if len(inst.Accounts) == 0 || len(t.partial) == 0 {
		return inst
	}
	var kept []InstallationAccount
	for _, ia := range inst.Accounts {
		if !t.excluded[ia.ToolAccountID] {
			kept = append(kept, ia)
		}
	}
	if len(kept) == 0 {
		return inst
	}
	inst.Accounts = kept
	if inst.ToolAccountID != nil && t.excluded[*inst.ToolAccountID] {
		id := kept[0].ToolAccountID
		inst.ToolAccountID = &id
	}
	return inst
}

// Serves reports whether an installation can serve a model on an account that may
// take the session.
func (t *CreditTargets) Serves(inst Installation, m AvailableModel) bool {
	prov := canonicalProvider(m.Account)
	if t.out[prov] || t.failing[inst.ID] {
		return false
	}
	if m.ToolAccountID > 0 && (t.excluded[m.ToolAccountID] || !t.quotaAllowed(m.ToolAccountID, m)) {
		return false
	}
	if !t.partial[prov] && !t.hasExcludedQuota(prov) && (m.ToolAccountID == 0 || (len(inst.Accounts) == 0 && inst.ToolAccountID == nil)) {
		return true
	}
	byID := indexToolAccounts(t.Accounts)
	if len(inst.Accounts) == 0 {
		if inst.ToolAccountID != nil {
			if t.excluded[*inst.ToolAccountID] {
				return false
			}
			if m.ToolAccountID > 0 && *inst.ToolAccountID != m.ToolAccountID {
				return false
			}
			return canonicalProvider(byID[*inst.ToolAccountID].Provider) == prov &&
				t.quotaAllowed(*inst.ToolAccountID, m)
		}
		if t.partial[prov] {
			return false
		}
		for _, acc := range t.Accounts {
			if !t.excluded[acc.ID] && canonicalProvider(acc.Provider) == prov && t.quotaAllowed(acc.ID, m) {
				return true
			}
		}
		return false
	}
	for _, ia := range inst.Accounts {
		if m.ToolAccountID > 0 && ia.ToolAccountID != m.ToolAccountID {
			continue
		}
		acc, ok := byID[ia.ToolAccountID]
		if !ok || t.excluded[ia.ToolAccountID] || canonicalProvider(acc.Provider) != prov {
			continue
		}
		if !t.quotaAllowed(ia.ToolAccountID, m) {
			continue
		}
		ids := ExtractDeclaredModelIDsFromArray(ia.Models)
		if len(ids) == 0 {
			return true
		}
		if _, _, matched := matchBoundAccountModel(acc, ids, m.ID); matched {
			return true
		}
	}
	return false
}

// AccountsFor are the accounts a launch of this installation may resolve to. An
// installation that lists no account runs on its own one, not on another account of
// the same provider linked elsewhere.
func (t *CreditTargets) AccountsFor(inst Installation, provider string) []ToolAccount {
	prov := canonicalProvider(provider)
	if !t.partial[prov] || len(inst.Accounts) > 0 || inst.ToolAccountID == nil {
		return t.Accounts
	}
	out := make([]ToolAccount, 0, len(t.Accounts))
	for _, acc := range t.Accounts {
		if canonicalProvider(acc.Provider) != prov || acc.ID == *inst.ToolAccountID {
			out = append(out, acc)
		}
	}
	return out
}

func (t *CreditTargets) AccountsForModel(inst Installation, model AvailableModel) []ToolAccount {
	accounts := t.AccountsFor(inst, model.Account)
	prov := canonicalProvider(model.Account)
	if !t.hasExcludedQuota(prov) {
		return accounts
	}
	out := make([]ToolAccount, 0, len(accounts))
	for _, acc := range accounts {
		if canonicalProvider(acc.Provider) == prov && !t.quotaAllowed(acc.ID, model) {
			continue
		}
		out = append(out, acc)
	}
	return out
}

func (t *CreditTargets) excludeQuota(accountID int64, provider string, pool ModelQuotaPool) {
	if pool == (ModelQuotaPool{}) {
		return
	}
	t.excludedQuotas[quotaPoolKey{accountID, pool.QuotaKey, pool.Sublimit}] = canonicalProvider(provider)
}

func (t *CreditTargets) hasExcludedQuota(provider string) bool {
	for _, prov := range t.excludedQuotas {
		if prov != "" && prov == provider {
			return true
		}
	}
	return false
}

func (t *CreditTargets) quotaAllowed(accountID int64, model AvailableModel) bool {
	restricted := false
	for key := range t.excludedQuotas {
		restricted = restricted || key.accountID == accountID
	}
	if !restricted {
		return true
	}
	if IsToolOwnPick(model.ID) {
		return false
	}
	pools := modelQuotaPools(model)
	for _, pool := range pools {
		if _, excluded := t.excludedQuotas[quotaPoolKey{accountID, pool.QuotaKey, pool.Sublimit}]; excluded {
			return false
		}
	}
	return len(pools) > 0
}

func modelQuotaPools(model AvailableModel) []ModelQuotaPool {
	var out []ModelQuotaPool
	for _, scope := range nonEmptyScopes(model.Scopes) {
		out = append(out, QuotaPoolOfScope(model.Account, scope))
	}
	if len(out) > 0 {
		return out
	}
	if pool := ResolveModelQuotaPool(model.Account, model.Tool, model.ID); pool != (ModelQuotaPool{}) {
		out = append(out, pool)
	}
	return out
}

func nonEmptyScopes(scopes []string) []string {
	var out []string
	for _, s := range scopes {
		if norm := strings.ToLower(strings.TrimSpace(s)); norm != "" {
			out = append(out, norm)
		}
	}
	return out
}

func linkedAccountIDs(inst Installation) []int64 {
	out := make([]int64, 0, len(inst.Accounts)+1)
	for _, ia := range inst.Accounts {
		out = append(out, ia.ToolAccountID)
	}
	if inst.ToolAccountID != nil {
		out = append(out, *inst.ToolAccountID)
	}
	return out
}

func QuotasBySubscription(accounts []ToolAccount, quotas []QuotaWindow) map[string][]QuotaWindow {
	byID := indexToolAccounts(accounts)
	out := make(map[string][]QuotaWindow, len(accounts)*2)
	for _, acc := range accounts {
		out[SubscriptionKey(acc.ID, acc.Provider)] = nil
	}
	for _, w := range quotas {
		if acc, ok := byID[w.ToolAccountID]; ok {
			key := SubscriptionKey(acc.ID, acc.Provider)
			out[key] = append(out[key], w)
			if prov := canonicalProvider(acc.Provider); prov != "" {
				out[prov] = append(out[prov], w)
			}
		}
	}
	return out
}
