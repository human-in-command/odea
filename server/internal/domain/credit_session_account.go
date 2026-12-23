package domain

import (
	"sort"
	"strings"
	"time"
)

// Whose credit a session runs on. Two accounts of one provider are two
// subscriptions: the exhaustion, the suspension or the failures of one say
// nothing about the sessions of the other. The failover, the reset wake-up and
// the message delivery all read the answer here.

// CreditBasis says what the credit of a session is judged on.
type CreditBasis string

const (
	// CreditBasisAccount: the session's own account is known.
	CreditBasisAccount CreditBasis = "account"
	// CreditBasisProvider: nothing says which account of the provider the session
	// runs on, so every account of that provider counts.
	CreditBasisProvider CreditBasis = "provider"
)

// SessionCreditAccount is the subscription a session is judged on. AccountID is
// 0 when Basis is CreditBasisProvider.
type SessionCreditAccount struct {
	AccountID int64
	Provider  string
	Basis     CreditBasis
}

// CreditSession is what is known of an open session's subscription.
type CreditSession struct {
	ToolAccountID  *int64
	InstallationID *int64
	MachineID      int64
	Tool           string
	Model          string
}

// ResolveSessionCreditAccount names the account of a session, in this order: the
// account recorded on it while its installation still uses it, the only linked
// account that serves its model, the installation's account when the tool runs
// one account at a time, the owner's only account at provider when the installation
// links no other provider. It never picks between two possible accounts: the answer
// is then provider itself, the one the caller judges a session of unknown account on.
func ResolveSessionCreditAccount(sess CreditSession, provider string, insts []Installation, accounts []ToolAccount) SessionCreditAccount {
	if acc, ok := knownSessionAccount(sess, insts, accounts); ok {
		return SessionCreditAccount{AccountID: acc.ID, Provider: canonicalProvider(acc.Provider), Basis: CreditBasisAccount}
	}
	prov := canonicalProvider(provider)
	if id, ok := soleAccountByProvider(accounts)[prov]; ok && linksOnlyProvider(sessionInstallation(sess, insts), prov, accounts) {
		return SessionCreditAccount{AccountID: id, Provider: prov, Basis: CreditBasisAccount}
	}
	return SessionCreditAccount{Provider: prov, Basis: CreditBasisProvider}
}

// SessionCreditProvider is the provider the failover judges a session of unknown
// account on: its recorded account's while the installation still uses it, else
// that of the account its model resolves to, else the one its tool draws on.
func SessionCreditProvider(sess CreditSession, insts []Installation, accounts []ToolAccount) string {
	if acc, ok := recordedSessionAccount(sess, sessionInstallation(sess, insts), accounts); ok {
		return canonicalProvider(acc.Provider)
	}
	if m := strings.TrimSpace(sess.Model); m != "" && !IsToolOwnPick(m) {
		if inst := toolInstallationOnMachine(sess, insts); inst != nil {
			res := ResolveLaunchAccount(LaunchAccountInput{Installation: *inst, ModelID: m, Accounts: accounts})
			if res.Provider != "" {
				return res.Provider
			}
		}
	}
	if prov := ToolInstallationsProviderOnMachine(sess.Tool, sess.MachineID, insts, accounts); prov != "" {
		return prov
	}
	return ProviderOfTool(sess.Tool)
}

// DeliveryCredit is what holds back the messages of a session.
type DeliveryCredit struct {
	Suspended bool
	// Exhausted is the window without credit left, nil when there is some.
	Exhausted *QuotaWindow
}

// DeliveryCreditOf reads what holds back the messages of a session, on the same
// account as the failover: a session whose messages wait is one the failover moves.
// A session of unknown account is judged on the provider of its installation for
// its credit, and on that of its tool for a suspension.
func (b CreditBoard) DeliveryCreditOf(sess CreditSession, insts []Installation, accounts []ToolAccount, now time.Time) DeliveryCredit {
	toolProvider := ToolProvider(sess.Tool)
	provider := toolProvider
	if inst := sessionInstallation(sess, insts); inst != nil {
		provider = InstallationProvider(*inst, accounts)
	}
	account := ResolveSessionCreditAccount(sess, provider, insts, accounts)
	state := b.StateOf(account)
	suspended := state.SuspendedSince != nil
	if account.Basis == CreditBasisProvider {
		suspended = b.byProvider[toolProvider].SuspendedSince != nil
	}
	return DeliveryCredit{
		Suspended: suspended,
		Exhausted: CreditExhausted(state.Windows, ScopesForModel(sess.Tool, sess.Model, account.Provider), now),
	}
}

func knownSessionAccount(sess CreditSession, insts []Installation, accounts []ToolAccount) (ToolAccount, bool) {
	inst := sessionInstallation(sess, insts)
	if acc, ok := recordedSessionAccount(sess, inst, accounts); ok {
		return acc, true
	}
	if inst == nil {
		return ToolAccount{}, false
	}
	byID := indexToolAccounts(accounts)
	acc, ok := soleServingAccount(*inst, sess.Model, byID)
	if !ok {
		acc, ok = singleAccountOfInstallation(*inst, sess.Model, accounts, byID)
	}
	return acc, ok && canonicalProvider(acc.Provider) != ""
}

// recordedSessionAccount is the account recorded on the session. It is written
// once, when the session starts: after the owner connects the tool to another
// account, only the installation says so, and the recorded one no longer counts.
// Without a known installation, nothing contradicts it.
func recordedSessionAccount(sess CreditSession, inst *Installation, accounts []ToolAccount) (ToolAccount, bool) {
	if sess.ToolAccountID == nil || *sess.ToolAccountID <= 0 {
		return ToolAccount{}, false
	}
	acc, ok := indexToolAccounts(accounts)[*sess.ToolAccountID]
	if !ok || canonicalProvider(acc.Provider) == "" || (inst != nil && !installationUsesAccount(*inst, acc.ID)) {
		return ToolAccount{}, false
	}
	return acc, true
}

// installationUsesAccount reports whether an installation still uses an account:
// one of its linked accounts, else its own. An installation that names none
// contradicts nothing.
func installationUsesAccount(inst Installation, accountID int64) bool {
	if len(inst.Accounts) > 0 {
		for _, ia := range inst.Accounts {
			if ia.ToolAccountID == accountID {
				return true
			}
		}
		return false
	}
	return inst.ToolAccountID == nil || *inst.ToolAccountID == accountID
}

// sessionInstallation is the installation a session runs on: the recorded one,
// else its tool's on its machine; nil when unknown.
func sessionInstallation(sess CreditSession, insts []Installation) *Installation {
	if sess.InstallationID != nil {
		for i := range insts {
			if insts[i].ID == *sess.InstallationID {
				return &insts[i]
			}
		}
	}
	return toolInstallationOnMachine(sess, insts)
}

func toolInstallationOnMachine(sess CreditSession, insts []Installation) *Installation {
	tool := NormalizeToolAlias(sess.Tool)
	if tool == "" {
		return nil
	}
	for i := range insts {
		if insts[i].MachineID == sess.MachineID && strings.EqualFold(NormalizeToolAlias(insts[i].Tool), tool) {
			return &insts[i]
		}
	}
	return nil
}

// linksOnlyProvider reports whether every account an installation names belongs to
// one provider; an unknown installation names none.
func linksOnlyProvider(inst *Installation, provider string, accounts []ToolAccount) bool {
	if inst == nil {
		return true
	}
	byID := indexToolAccounts(accounts)
	for _, id := range linkedAccountIDs(*inst) {
		if acc, ok := byID[id]; ok && canonicalProvider(acc.Provider) != provider {
			return false
		}
	}
	return true
}

// soleServingAccount is the only linked account that can serve a model. An
// account that declares no model list could serve it too, so it leaves a doubt
// as soon as another one is linked.
func soleServingAccount(inst Installation, model string, byID map[int64]ToolAccount) (ToolAccount, bool) {
	candidates := boundAccountCandidates(inst, byID)
	if m := strings.TrimSpace(model); m != "" && !IsToolOwnPick(m) {
		exact, relaxed, undeclared := classifyBoundAccountMatches(inst, m, byID)
		candidates = exact
		if len(candidates) == 0 {
			candidates = relaxed
		}
		candidates = append(candidates[:len(candidates):len(candidates)], undeclared...)
	}
	if len(candidates) != 1 {
		return ToolAccount{}, false
	}
	return candidates[0].acc, true
}

// singleAccountOfInstallation is the account of an installation whose tool is not
// declared as running several at once. A model that names another provider of the
// owner contradicts it.
func singleAccountOfInstallation(inst Installation, model string, accounts []ToolAccount, byID map[int64]ToolAccount) (ToolAccount, bool) {
	if inst.ToolAccountID == nil || ParallelAccountsOfInstallation(inst) == ParallelAccountsYes {
		return ToolAccount{}, false
	}
	acc, ok := byID[*inst.ToolAccountID]
	if !ok {
		return ToolAccount{}, false
	}
	named := resolveLegacyTargetProvider("", model, accounts)
	return acc, named == "" || named == canonicalProvider(acc.Provider)
}

// soleAccountByProvider maps each provider the owner has exactly one account at
// to that account.
func soleAccountByProvider(accounts []ToolAccount) map[string]int64 {
	count := make(map[string]int)
	out := make(map[string]int64)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		count[prov]++
		out[prov] = acc.ID
	}
	for prov, n := range count {
		if n != 1 || prov == "" || out[prov] <= 0 {
			delete(out, prov)
		}
	}
	return out
}

// CreditState is what is known of the credit of one account, or of a provider as
// a whole.
type CreditState struct {
	Windows []QuotaWindow
	// SuspendedSince dates a suspension that moves open sessions elsewhere; nil
	// without one.
	SuspendedSince *time.Time
	// Failing: its launches fail repeatedly.
	Failing    bool
	ManualOnly bool
}

// CreditBoard holds the credit of an owner's accounts, and of each provider for
// the sessions whose account is unknown.
type CreditBoard struct {
	byAccount  map[int64]CreditState
	byProvider map[string]CreditState
}

// NewCreditBoard reads the state of every account of an owner.
func NewCreditBoard(accounts []ToolAccount, windows []QuotaWindow, outcomes []ProviderLaunchOutcome, now time.Time) CreditBoard {
	b := CreditBoard{byAccount: make(map[int64]CreditState), byProvider: make(map[string]CreditState)}
	windowsByAccount := groupQuotasByAccount(windows)
	providerSuspensions := SwitchingSuspensions(accounts)
	providerFailures := ProviderRepeatedLaunchFailures(outcomes, now)
	accountFailures := accountRepeatedLaunchFailures(outcomes, accounts, now)
	suspensions := ReadSuspensions(accounts)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		_, failing := accountFailures[acc.ID]
		b.byAccount[acc.ID] = CreditState{
			Windows:        windowsByAccount[acc.ID],
			SuspendedSince: suspensions.switchesSince(acc, providerSuspensions),
			Failing:        failing,
			ManualOnly:     acc.ManualOnly,
		}
		p := b.byProvider[prov]
		p.Windows = append(p.Windows, windowsByAccount[acc.ID]...)
		p.ManualOnly = p.ManualOnly || acc.ManualOnly
		b.byProvider[prov] = p
	}
	for prov, at := range providerSuspensions {
		p := b.byProvider[prov]
		p.SuspendedSince = &at
		b.byProvider[prov] = p
	}
	for prov := range providerFailures {
		p := b.byProvider[prov]
		p.Failing = true
		b.byProvider[prov] = p
	}
	return b
}

// StateOf is the credit a session is judged on: its account's, or its whole
// provider's when the account is unknown.
func (b CreditBoard) StateOf(a SessionCreditAccount) CreditState {
	if a.Basis == CreditBasisAccount {
		return b.byAccount[a.AccountID]
	}
	return b.byProvider[canonicalProvider(a.Provider)]
}

// Quiet reports whether nothing on the board can stop a session.
func (b CreditBoard) Quiet() bool {
	for _, p := range b.byProvider {
		if len(p.Windows) > 0 || p.SuspendedSince != nil || p.Failing {
			return false
		}
	}
	for _, a := range b.byAccount {
		if a.SuspendedSince != nil || a.Failing {
			return false
		}
	}
	return true
}

// EarliestSuspension dates the oldest suspension that moves sessions, nil
// without one.
func (b CreditBoard) EarliestSuspension() *time.Time {
	var out *time.Time
	keep := func(at *time.Time) {
		if at != nil && (out == nil || at.Before(*out)) {
			out = at
		}
	}
	for _, p := range b.byProvider {
		keep(p.SuspendedSince)
	}
	for _, a := range b.byAccount {
		keep(a.SuspendedSince)
	}
	return out
}

// CreditUnavailability says why a subscription cannot serve a session. Window is
// the exhausted one, set for that cause only.
type CreditUnavailability struct {
	Cause          UnavailableCause
	Window         QuotaWindow
	SuspendedSince *time.Time
}

// Unavailable reports why this credit cannot serve a session whose model draws on
// these scopes; nil when it can. turnCut: a usage limit cut its last turn.
func (s CreditState) Unavailable(scopes []string, turnCut bool, now time.Time) *CreditUnavailability {
	if s.SuspendedSince != nil {
		return &CreditUnavailability{Cause: UnavailableCauseSuspended, SuspendedSince: s.SuspendedSince}
	}
	if w := CreditExhausted(s.Windows, scopes, now); w != nil {
		return &CreditUnavailability{Cause: UnavailableCauseExhausted, Window: *w}
	}
	if s.Failing {
		return &CreditUnavailability{Cause: UnavailableCauseLaunchFailures}
	}
	if turnCut {
		return &CreditUnavailability{Cause: UnavailableCauseTurnCut}
	}
	return nil
}

// accountRepeatedLaunchFailures is ProviderRepeatedLaunchFailures account by
// account. A launch that names no account of the owner counts for the only
// account of its provider, and for none when there are several.
func accountRepeatedLaunchFailures(outcomes []ProviderLaunchOutcome, accounts []ToolAccount, now time.Time) map[int64]time.Time {
	byID := indexToolAccounts(accounts)
	sole := soleAccountByProvider(accounts)
	byAccount := make(map[int64][]ProviderLaunchOutcome)
	for _, o := range outcomes {
		id := o.AccountID
		if _, own := byID[id]; !own || id <= 0 {
			id = sole[canonicalProvider(o.Provider)]
		}
		if id > 0 {
			byAccount[id] = append(byAccount[id], o)
		}
	}
	return repeatedLaunchFailures(byAccount, now)
}

// repeatedLaunchFailures keeps the groups of launches that end with at least
// LaunchFailureThreshold failures in a row within LaunchFailureWindow, with the
// date of the latest one.
func repeatedLaunchFailures[K comparable](groups map[K][]ProviderLaunchOutcome, now time.Time) map[K]time.Time {
	out := make(map[K]time.Time)
	for key, group := range groups {
		list := make([]ProviderLaunchOutcome, 0, len(group))
		for _, o := range group {
			if !o.FinishedAt.IsZero() && !o.FinishedAt.After(now) && now.Sub(o.FinishedAt) <= LaunchFailureWindow {
				list = append(list, o)
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			if !list[i].FinishedAt.Equal(list[j].FinishedAt) {
				return list[i].FinishedAt.After(list[j].FinishedAt)
			}
			// A simultaneous success conservatively breaks a failure streak.
			return list[i].Succeeded && !list[j].Succeeded
		})
		failures := 0
		for _, o := range list {
			if o.Succeeded {
				break
			}
			failures++
		}
		if failures >= LaunchFailureThreshold {
			out[key] = list[0].FinishedAt
		}
	}
	return out
}
