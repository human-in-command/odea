package domain

import (
	"fmt"
	"strings"
	"time"
)

// Account suspension (#121, #2323): each subscription carries its own mark
// without spilling onto siblings or newly added accounts.

type Suspensions struct {
	accounts      map[int64]bool
	any           bool
	anyByProvider map[string]bool
	allByProvider map[string]bool
}

// ReadSuspensions reads the suspensions of an owner's accounts.
func ReadSuspensions(accounts []ToolAccount) Suspensions {
	s := Suspensions{
		accounts:      make(map[int64]bool, len(accounts)),
		anyByProvider: make(map[string]bool),
		allByProvider: make(map[string]bool),
	}
	activeByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		s.accounts[acc.ID] = acc.Suspended
		if acc.Suspended {
			s.any = true
			if prov != "" {
				s.anyByProvider[prov] = true
			}
		} else if prov != "" {
			activeByProv[prov] = true
		}
	}
	for prov := range s.anyByProvider {
		if !activeByProv[prov] {
			s.allByProvider[prov] = true
		}
	}
	return s
}

func (s Suspensions) covers(acc ToolAccount) bool {
	return acc.Suspended
}

func (s Suspensions) Any() bool { return s.any }

func (s Suspensions) Account(id int64) bool { return s.accounts[id] }

// Provider reports whether a use of the provider whose account is unknown counts
// as suspended: one suspended account is enough.
func (s Suspensions) Provider(provider string) bool {
	return s.anyByProvider[canonicalProvider(provider)]
}

func (s Suspensions) AllOfProvider(provider string) bool {
	return s.allByProvider[canonicalProvider(provider)]
}

// Installation reports whether the account an installation is linked to is
// suspended; without a known one, the installation is suspended only when
// every account of its provider is suspended.
func (s Suspensions) Installation(inst Installation, accounts []ToolAccount) bool {
	if inst.ToolAccountID != nil {
		if suspended, known := s.accounts[*inst.ToolAccountID]; known {
			return suspended
		}
	}
	return s.AllOfProvider(InstallationProvider(inst, accounts))
}

// switchesSince dates the suspension of an account when it moves open sessions
// elsewhere. Each subscription carries its own date without spilling onto siblings.
func (s Suspensions) switchesSince(acc ToolAccount) *time.Time {
	if acc.Suspended {
		return acc.SwitchesSessionsSince
	}
	return nil
}

// SuspendedProviders returns the providers whose every account is suspended: no
// model of theirs can be served.
func SuspendedProviders(accounts []ToolAccount) map[string]bool {
	s := ReadSuspensions(accounts)
	out := make(map[string]bool, len(s.allByProvider))
	for prov := range s.allByProvider {
		out[prov] = true
	}
	return out
}

func SuspendedAccounts(accounts []ToolAccount) map[string]bool {
	s := ReadSuspensions(accounts)
	out := make(map[string]bool, len(s.allByProvider))
	for _, acc := range accounts {
		if acc.Suspended {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
		}
	}
	for prov := range s.allByProvider {
		out[prov] = true
	}
	return out
}

// SwitchingSuspensions returns the providers with a suspended account whose open
// sessions must be switched elsewhere, with the date of their suspension: what a
// session of unknown account is judged on. A suspension made before
// switching existed carries no such mark and leaves sessions where they are.
func SwitchingSuspensions(accounts []ToolAccount) map[string]time.Time {
	out := make(map[string]time.Time)
	unmarked := make(map[string]bool)
	for _, acc := range accounts {
		if !acc.Suspended {
			continue
		}
		prov := strings.ToLower(strings.TrimSpace(acc.Provider))
		if acc.SwitchesSessionsSince == nil {
			unmarked[prov] = true
			continue
		}
		if at, ok := out[prov]; !ok || acc.SwitchesSessionsSince.Before(at) {
			out[prov] = *acc.SwitchesSessionsSince
		}
	}
	for prov := range unmarked {
		delete(out, prov)
	}
	return out
}

// InstallationProvider is the provider an installation draws on: its linked
// account's provider, else the provider of its tool.
func InstallationProvider(inst Installation, accounts []ToolAccount) string {
	if inst.ToolAccountID != nil {
		for _, acc := range accounts {
			if acc.ID == *inst.ToolAccountID {
				return strings.ToLower(strings.TrimSpace(acc.Provider))
			}
		}
	}
	return ToolProvider(inst.Tool)
}

func ToolProvider(tool string) string {
	return strings.ToLower(ProviderOfTool(NormalizeToolAlias(strings.TrimSpace(tool))))
}

// ToolInstallationsProvider is the provider the installations of a tool draw on
// when they all draw on the same one (their linked account's provider, else the
// tool's). "" when no installation matches, or when they draw on several
// providers and a name alone cannot say which account a report belongs to.
func ToolInstallationsProvider(tool string, insts []Installation, accounts []ToolAccount) string {
	norm := NormalizeToolAlias(strings.TrimSpace(tool))
	provider := ""
	for _, inst := range insts {
		if !strings.EqualFold(NormalizeToolAlias(inst.Tool), norm) {
			continue
		}
		prov := InstallationProvider(inst, accounts)
		if prov == "" {
			continue
		}
		if provider == "" {
			provider = prov
		} else if provider != prov {
			return ""
		}
	}
	return provider
}

// ToolInstallationsProviderOnMachine is ToolInstallationsProvider restricted
// to one machine's installations (machineID <= 0: every machine). A tool
// served by different accounts on different machines is unambiguous on each
// machine even though the owner's installations as a whole are not.
func ToolInstallationsProviderOnMachine(tool string, machineID int64, insts []Installation, accounts []ToolAccount) string {
	if machineID > 0 {
		onMachine := make([]Installation, 0, len(insts))
		for _, inst := range insts {
			if inst.MachineID == machineID {
				onMachine = append(onMachine, inst)
			}
		}
		insts = onMachine
	}
	return ToolInstallationsProvider(tool, insts, accounts)
}

// WithoutSuspendedInstallations drops installations whose accounts are all
// suspended, and filters suspended accounts out of multi-account installations,
// so that automatic selection never sees a suspended subscription.
func WithoutSuspendedInstallations(insts []Installation, accounts []ToolAccount) []Installation {
	suspensions := ReadSuspensions(accounts)
	if !suspensions.Any() {
		return insts
	}
	out := make([]Installation, 0, len(insts))
	for _, inst := range insts {
		if len(inst.Accounts) > 0 {
			var kept []InstallationAccount
			for _, ia := range inst.Accounts {
				if !suspensions.Account(ia.ToolAccountID) {
					kept = append(kept, ia)
				}
			}
			if len(kept) == 0 {
				continue
			}
			inst.Accounts = kept
			if suspensions.Installation(inst, accounts) {
				id := kept[0].ToolAccountID
				inst.ToolAccountID = &id
			}
			out = append(out, inst)
			continue
		}
		if suspensions.Installation(inst, accounts) {
			continue
		}
		out = append(out, inst)
	}
	return out
}

// AllKnownInstallationsSuspended reports whether insts names at least one tool
// and every installation it names is taken out by a suspended provider, so
// that no usable installation remains. With no named installation it reports
// false: nothing is known, which is not the same as everything known being
// suspended (#732).
func AllKnownInstallationsSuspended(insts []Installation, accounts []ToolAccount) bool {
	known := false
	for _, inst := range insts {
		if strings.TrimSpace(inst.Tool) != "" {
			known = true
			break
		}
	}
	if !known {
		return false
	}
	for _, inst := range WithoutSuspendedInstallations(insts, accounts) {
		if strings.TrimSpace(inst.Tool) != "" {
			return false
		}
	}
	return true
}

// SuspendedRefusal is the deterministic 409 for a launch or handoff aimed at a
// suspended subscription.
func SuspendedRefusal(provider, tool string) *Refusal {
	return Conflict(
		CodeAccountSuspended,
		fmt.Sprintf("The %s subscription is suspended: Odea does not use it, even with an explicit tool or model (%s).", provider, strings.TrimSpace(tool)),
		"Resume it in Subscriptions, or pick another tool or model.",
	)
}

// CheckAccountNotSuspended refuses a launch on a suspended account. known is false
// when the account is not one of the owner's: nothing is judged.
func CheckAccountNotSuspended(accountID int64, tool string, accounts []ToolAccount) (refusal *Refusal, known bool) {
	acc, known := indexToolAccounts(accounts)[accountID]
	if !known || !ReadSuspensions(accounts).Account(accountID) {
		return nil, known
	}
	return SuspendedRefusal(canonicalProvider(acc.Provider), tool), true
}

// CheckInstallationNotSuspended refuses an installation whose account is suspended.
func CheckInstallationNotSuspended(inst Installation, accounts []ToolAccount) *Refusal {
	if ReadSuspensions(accounts).Installation(inst, accounts) {
		return SuspendedRefusal(InstallationProvider(inst, accounts), inst.Tool)
	}
	return nil
}

// CheckUnnamedAccountNotSuspended refuses a queued launch that names no account, on
// the installation it targets. When the tool runs several accounts at once, nothing
// says which one it takes: one suspended account counts for its whole provider.
func CheckUnnamedAccountNotSuspended(inst Installation, accounts []ToolAccount) *Refusal {
	if ParallelAccountsOfInstallation(inst) != ParallelAccountsYes {
		return CheckInstallationNotSuspended(inst, accounts)
	}
	suspensions := ReadSuspensions(accounts)
	if prov := InstallationProvider(inst, accounts); suspensions.Provider(prov) {
		return SuspendedRefusal(prov, inst.Tool)
	}
	byID := indexToolAccounts(accounts)
	for _, ia := range inst.Accounts {
		if !suspensions.Provider(byID[ia.ToolAccountID].Provider) {
			return nil
		}
	}
	if len(inst.Accounts) == 0 {
		return nil
	}
	return SuspendedRefusal(canonicalProvider(byID[inst.Accounts[0].ToolAccountID].Provider), inst.Tool)
}

// CheckToolNotSuspended refuses a tool no account in play serves. The tool's
// installations in insts decide (same rule as WithoutSuspendedInstallations); with
// none, the provider of the tool name itself.
func CheckToolNotSuspended(tool string, insts []Installation, accounts []ToolAccount) *Refusal {
	norm := NormalizeToolAlias(strings.TrimSpace(tool))
	if norm == "" {
		return nil
	}
	suspensions := ReadSuspensions(accounts)
	if !suspensions.Any() {
		return nil
	}
	matched := false
	for _, inst := range insts {
		if !strings.EqualFold(NormalizeToolAlias(inst.Tool), norm) {
			continue
		}
		matched = true
		if len(inst.Accounts) > 0 {
			if ref := checkLinkedAccountsNotSuspended(inst, accounts, suspensions); ref != nil {
				return ref
			}
			continue
		}
		if suspensions.Installation(inst, accounts) {
			return SuspendedRefusal(InstallationProvider(inst, accounts), inst.Tool)
		}
	}
	if !matched {
		if prov := ToolProvider(norm); suspensions.AllOfProvider(prov) {
			return SuspendedRefusal(prov, norm)
		}
	}
	return nil
}

// checkLinkedAccountsNotSuspended refuses an installation whose linked accounts are
// all suspended.
func checkLinkedAccountsNotSuspended(inst Installation, accounts []ToolAccount, suspensions Suspensions) *Refusal {
	for _, ia := range inst.Accounts {
		if !suspensions.Account(ia.ToolAccountID) {
			return nil
		}
	}
	first := indexToolAccounts(accounts)[inst.Accounts[0].ToolAccountID]
	return SuspendedRefusal(canonicalProvider(first.Provider), inst.Tool)
}

// AllAccountsSuspendedRefusal is the 409 returned when every tool a machine could
// launch belongs to a suspended provider.
func AllAccountsSuspendedRefusal(machine string) *Refusal {
	return Conflict(
		CodeAccountSuspended,
		fmt.Sprintf("Every tool available on machine %q belongs to a suspended subscription.", machine),
		"Resume a subscription in Subscriptions, or launch on another machine.",
	)
}

func SessionTool(adapter, agentType string) string {
	for _, raw := range []string{adapter, agentType} {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		if ProviderOfTool(v) != "" {
			return v
		}
		if strings.Contains(v, "claude") {
			return "claude-code"
		}
		if strings.Contains(v, "gemini") {
			return "gemini"
		}
		if strings.Contains(v, "zcode") || strings.Contains(v, "glm") {
			return "zcode"
		}
		if strings.Contains(v, "codex") {
			return "codex"
		}
		if strings.Contains(v, "cursor") {
			return "cursor-agent"
		}
	}
	return ""
}

func InferSessionTool(adapter, agentType string) string {
	return SessionTool(adapter, agentType)
}
