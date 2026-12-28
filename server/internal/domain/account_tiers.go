package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Refusal code when assigning a second account to a tool that does not support
// multiple accounts in parallel.
const CodeParallelAccountsUnsupported apiv3.RefusalCode = "parallel_accounts_unsupported"

// Refusal code when attempting to override the billing tier of a local account.
const CodeLocalBillingTierProtected apiv3.RefusalCode = "local_billing_tier_protected"

// Account type values matching the tool_accounts.type schema constraint.
const (
	AccountTypeSubscription = "subscription"
	AccountTypeAPI          = "api"
	AccountTypeLocal        = "local"
)

// LocalAccountProvider: the provider of every account of type local. The
// machine's local endpoint has its own id (provider_id in the machine
// configuration) — that id stays in the account's key and in the models'
// prefix, never in the provider, whoever declares the account.
const LocalAccountProvider = AccountTypeLocal

// NormalizeToolAccount: the account rules that hold whoever declares the
// account and whatever the connector's version — an account of type local
// has the provider "local". Applied once, where every account input goes
// through (the accounts upsert).
func NormalizeToolAccount(acc ToolAccount) ToolAccount {
	if strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeLocal) {
		acc.Provider = LocalAccountProvider
	}
	return acc
}

// BillingTier aliases apiv3.BillingTier so domain, httpapi, and connector share
// the closed list defined once in shared/apiv3.
type BillingTier = apiv3.BillingTier

const (
	BillingTierLocal = apiv3.BillingTierLocal
	BillingTierFree  = apiv3.BillingTierFree
	BillingTierPaid  = apiv3.BillingTierPaid
)

// AllBillingTiers returns every canonical billing tier value, in preference order for
// ordered automatic account choice: local endpoints first, then free, then paid.
func AllBillingTiers() []BillingTier {
	return apiv3.AllBillingTiers()
}

// ParseBillingTier normalizes raw (trimmed, lowercased) and reports whether it names one
// of the canonical billing tiers; an empty or unknown value returns ("", false).
func ParseBillingTier(raw string) (BillingTier, bool) {
	return apiv3.ParseBillingTier(raw)
}

// InstallationAccount represents one account bound to a machine tool installation
// (row in installation_accounts).
type InstallationAccount struct {
	InstallationID int64
	ToolAccountID  int64
	Provider       string
	Label          string
	IsDefault      bool
	Models         []byte
	MaxSlots       *int
	AvailableSlots *int
	Available      *bool
	Status         string
	Warm           *bool
	MeasuredAt     *time.Time
}

func IsValidAccountType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case AccountTypeSubscription, AccountTypeAPI, AccountTypeLocal:
		return true
	default:
		return false
	}
}

func IsValidBillingTier(t string) bool {
	switch BillingTier(strings.ToLower(strings.TrimSpace(t))) {
	case BillingTierLocal, BillingTierFree, BillingTierPaid:
		return true
	default:
		return false
	}
}

// IsValidBillingTierOverride reports whether t is a valid operator override value
// ('free' or 'paid' — the strict 2-state choice; empty is not accepted anymore).
func IsValidBillingTierOverride(t string) bool {
	switch BillingTier(strings.ToLower(strings.TrimSpace(t))) {
	case BillingTierFree, BillingTierPaid:
		return true
	default:
		return false
	}
}

// EffectiveBillingTier resolves the effective billing tier from a detected tier
// and an optional operator override. Local accounts remain protected and cannot
// be overridden to free or paid.
func EffectiveBillingTier(detected, override BillingTier) BillingTier {
	det := NormalizeBillingTier(detected, "")
	if det == BillingTierLocal {
		return BillingTierLocal
	}
	switch BillingTier(strings.ToLower(strings.TrimSpace(string(override)))) {
	case BillingTierFree:
		return BillingTierFree
	case BillingTierPaid:
		return BillingTierPaid
	}
	return det
}

// EffectiveAccountBillingTier resolves the effective billing tier of a ToolAccount.
func EffectiveAccountBillingTier(acc ToolAccount) BillingTier {
	return EffectiveBillingTier(DerivedBillingTierFromAllowances(acc), acc.BillingTierOverride)
}

// EffectiveAutoPick resolves whether an unmeasured account is eligible for
// automatic selection from its persisted tool_account_choices(kind='auto_pick')
// state ('confirmed', 'excluded', or empty when absent) and its effective
// billing tier. Confirmed returns true, excluded returns false, and an absent
// row defaults to true on free accounts (and false otherwise).
func EffectiveAutoPick(choiceState string, effectiveTier BillingTier) bool {
	switch strings.ToLower(strings.TrimSpace(choiceState)) {
	case "confirmed":
		return true
	case "excluded":
		return false
	default:
		return effectiveTier == BillingTierFree
	}
}

// CheckBillingTierOverride validates an operator override change on a tool account.
// Local accounts are protected with a deterministic 409 Conflict refusal; anything but
// the strict 2-state choice ("free" or "paid", never empty) returns a 422 invalid_field
// refusal.
func CheckBillingTierOverride(detected BillingTier, accountType string, override BillingTier) *Refusal {
	if NormalizeBillingTier(detected, accountType) == BillingTierLocal {
		return Conflict(
			CodeLocalBillingTierProtected,
			"Local inference accounts always stay in the local billing tier and cannot be overridden.",
			"Only non-local accounts can be overridden to free or paid.",
		)
	}
	if !IsValidBillingTierOverride(string(override)) {
		return InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("billing_tier_override %q is invalid.", override),
			"Use \"free\" or \"paid\".",
		)
	}
	return nil
}

// IsValidInstallationAccountStatus reports whether s is empty or a valid
// installation_accounts.status value ('ready', 'busy', 'offline').
func IsValidInstallationAccountStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "ready", "busy", "offline":
		return true
	default:
		return false
	}
}

// NormalizeBillingTier resolves the effective billing tier of an account,
// defaulting local accounts to "local" and all others to "paid".
func NormalizeBillingTier(tier BillingTier, accountType string) BillingTier {
	switch BillingTier(strings.ToLower(strings.TrimSpace(string(tier)))) {
	case BillingTierLocal:
		return BillingTierLocal
	case BillingTierFree:
		return BillingTierFree
	case BillingTierPaid:
		return BillingTierPaid
	}
	if strings.EqualFold(strings.TrimSpace(accountType), AccountTypeLocal) {
		return BillingTierLocal
	}
	return BillingTierPaid
}

// keylessProviders declares the providers a tool is served by without any
// account, at no cost.
var keylessProviders = map[string]bool{
	"opencode": true,
}

// IsKeylessProvider reports whether provider works without a user credential
// (either a keyless free provider or local models).
func IsKeylessProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return keylessProviders[p] || p == AccountTypeLocal
}

// DefaultAccountBillingTier is the tier of the default account Odea opens for
// provider when a machine names none: free for a keyless provider, else ""
// (nothing detected, the account type decides).
func DefaultAccountBillingTier(provider string) BillingTier {
	if keylessProviders[strings.ToLower(strings.TrimSpace(provider))] {
		return BillingTierFree
	}
	return ""
}

// InstallationMissingCredential reports whether an installation declared a
// missing credential and has no bound account for a provider that requires one.
func InstallationMissingCredential(inst Installation) bool {
	prov := ProviderOfTool(inst.Tool)
	if prov == "" || IsKeylessProvider(prov) {
		return false
	}
	if inst.ToolAccountID != nil && *inst.ToolAccountID > 0 {
		return false
	}
	if len(inst.Accounts) > 0 {
		return false
	}
	return ReadCapabilities(inst.Capabilities).CredentialMissing
}

// IsHiddenDefaultAccount reports whether a legacy `<provider>:default` row for
// a credentialed provider should stay hidden from the Subscriptions screen while
// keeping its row in the database so past sessions and usage remain readable.
func IsHiddenDefaultAccount(provider, key, accountType string) bool {
	if IsKeylessProvider(provider) || strings.EqualFold(strings.TrimSpace(accountType), AccountTypeLocal) {
		return false
	}
	return IsDefaultAccountKey(provider, key)
}

func billingTierRank(tier BillingTier) int {
	switch tier {
	case BillingTierLocal:
		return 0
	case BillingTierFree:
		return 1
	default:
		return 2
	}
}

// ParallelAccountsFact is what a tool's connectors say about running several
// accounts at once on a machine. Unknown is not No: a connector that does not
// send the fact yet keeps the cautious answer, one account at a time, and the
// refusal says why.
type ParallelAccountsFact string

const (
	ParallelAccountsYes     ParallelAccountsFact = "yes"
	ParallelAccountsNo      ParallelAccountsFact = "no"
	ParallelAccountsUnknown ParallelAccountsFact = "unknown"
)

// InstallationParallelAccountsFact reads the fact the connector of one
// installation declared.
func InstallationParallelAccountsFact(capabilities []byte) ParallelAccountsFact {
	parallel := ReadCapabilities(capabilities).ParallelAccounts
	switch {
	case parallel == nil:
		return ParallelAccountsUnknown
	case *parallel:
		return ParallelAccountsYes
	default:
		return ParallelAccountsNo
	}
}

// ParallelAccountsOfInstallation is the one reader of whether an installation
// runs several accounts at once, for launches, failover and attachment. An
// installation that already binds several accounts runs them as it always did,
// so an unknown fact counts as yes for it; otherwise the declared fact decides.
func ParallelAccountsOfInstallation(inst Installation) ParallelAccountsFact {
	if inst.ParallelAccounts != nil {
		if *inst.ParallelAccounts {
			return ParallelAccountsYes
		}
		return ParallelAccountsNo
	}
	fact := InstallationParallelAccountsFact(inst.Capabilities)
	if fact == ParallelAccountsUnknown && len(inst.Accounts) > 1 {
		return ParallelAccountsYes
	}
	return fact
}

// CombineParallelAccounts reads the facts of several installations of one tool:
// yes only when every one says yes, no as soon as one says no, unknown otherwise
// (and when there is none).
func CombineParallelAccounts(facts []ParallelAccountsFact) ParallelAccountsFact {
	if len(facts) == 0 {
		return ParallelAccountsUnknown
	}
	combined := ParallelAccountsYes
	for _, f := range facts {
		switch f {
		case ParallelAccountsNo:
			return ParallelAccountsNo
		case ParallelAccountsUnknown:
			combined = ParallelAccountsUnknown
		}
	}
	return combined
}

// IsNativeProvider reports whether provider is the tool's own provider, the
// one ahead of third-party routers in within-family ordering of automatic choice.
func IsNativeProvider(tool, provider string) bool {
	native := ProviderOfTool(tool)
	if native == "" {
		return false
	}
	return strings.EqualFold(native, strings.TrimSpace(provider))
}

// requiresKnownModel declares the tools whose connector refuses a launch when no
// model is known: they never fall back to their own default, which may be paid.
var requiresKnownModel = map[string]bool{
	"opencode": true,
	"pi":       true,
	"dsh":      true,
}

// RequiresKnownModel reports whether tool cannot be launched without a model
// declared by its installation.
func RequiresKnownModel(tool string) bool {
	return requiresKnownModel[strings.ToLower(NormalizeToolAlias(tool))]
}

// LocalAccountHasCapacity checks whether a local account binding on an
// installation can accept a new automatic launch. Ground truth (rule 5):
// requires both server-side active session count (ended_at IS NULL) below
// max_slots AND installation-reported available == true with available_slots > 0
// when reported. Unknown availability (Available == nil) is never picked.
func LocalAccountHasCapacity(ia InstallationAccount, activeSessions int) (bool, string) {
	if ia.Available == nil {
		return false, "unknown_availability"
	}
	status := strings.ToLower(strings.TrimSpace(ia.Status))
	if !*ia.Available || status == "offline" {
		return false, "local_unavailable"
	}
	if status == "busy" {
		return false, "local_busy"
	}
	if ia.AvailableSlots != nil && *ia.AvailableSlots <= 0 {
		return false, "local_full"
	}
	if ia.MaxSlots != nil && activeSessions >= *ia.MaxSlots {
		return false, "local_full"
	}
	return true, ""
}

func CountActiveSessionsByAccount(sessions []ArbitrationSession) map[int64]int {
	counts := make(map[int64]int)
	for _, s := range sessions {
		if s.ToolAccountID != nil && *s.ToolAccountID > 0 {
			counts[*s.ToolAccountID]++
		}
	}
	return counts
}

// CheckParallelAccountAssignment refuses assigning a second distinct account to
// a tool that does not run several accounts at once (fact not yes), returning a
// 409 Conflict naming the account already attached and saying why: the tool
// declared it does not, or no connector has declared it yet.
func CheckParallelAccountAssignment(tool string, fact ParallelAccountsFact, existing []ToolAccount, candidate ToolAccount) *Refusal {
	normTool := NormalizeToolAlias(tool)
	if normTool == "" || fact == ParallelAccountsYes {
		return nil
	}
	for _, acc := range existing {
		if (candidate.ID > 0 && acc.ID == candidate.ID) ||
			(strings.TrimSpace(candidate.Key) != "" && strings.EqualFold(strings.TrimSpace(acc.Key), strings.TrimSpace(candidate.Key))) {
			return nil
		}
	}
	if len(existing) == 0 {
		return nil
	}
	current := existing[0]
	currentName := strings.TrimSpace(current.Label)
	if currentName == "" {
		currentName = current.Provider
	}
	if fact == ParallelAccountsUnknown {
		return Conflict(
			CodeParallelAccountsUnsupported,
			fmt.Sprintf("Tool %q does not say yet whether it runs several accounts at once: no connector has declared it, so account %q (%s) is the only one attached.", normTool, currentName, current.Provider),
			fmt.Sprintf("Update the connector on the machine that runs %q so it declares this, then assign the second account again; or detach account %q first.", normTool, currentName),
		)
	}
	return Conflict(
		CodeParallelAccountsUnsupported,
		fmt.Sprintf("Tool %q does not support multiple accounts in parallel: account %q (%s) is already attached.", normTool, currentName, current.Provider),
		fmt.Sprintf("Detach or replace account %q before assigning another account to %q, or use a tool that supports parallel accounts.", currentName, normTool),
	)
}

func ManualOnlyAccounts(accounts []ToolAccount) map[string]bool {
	out := make(map[string]bool)
	manualByProv := make(map[string]bool)
	autoByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if acc.ManualOnly || IsAccountExplicitOnly(acc) {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
			if prov != "" {
				manualByProv[prov] = true
			}
		} else if prov != "" {
			autoByProv[prov] = true
		}
	}
	for prov := range manualByProv {
		if !autoByProv[prov] {
			out[prov] = true
		}
	}
	return out
}

// BillingTiersOf maps each subscription to its effective billing tier.
func BillingTiersOf(accounts []ToolAccount) map[string]BillingTier {
	out := make(map[string]BillingTier, len(accounts)*2)
	for _, acc := range accounts {
		prov := strings.ToLower(strings.TrimSpace(acc.Provider))
		tier := EffectiveAccountBillingTier(acc)
		if acc.ID > 0 {
			out[SubscriptionKey(acc.ID, prov)] = tier
		}
		if prov == "" {
			continue
		}
		if prev, ok := out[prov]; !ok || billingTierRank(tier) < billingTierRank(prev) {
			out[prov] = tier
		}
	}
	return out
}

// LocalUnavailableOf returns the refusal reason for each local subscription
// with no usable capacity.
func LocalUnavailableOf(installations []Installation, accounts []ToolAccount, activeByAccount map[int64]int) map[string]string {
	accByID := make(map[int64]ToolAccount, len(accounts))
	var localAccounts []ToolAccount
	for _, acc := range accounts {
		accByID[acc.ID] = acc
		if EffectiveAccountBillingTier(acc) == BillingTierLocal {
			localAccounts = append(localAccounts, acc)
		}
	}
	if len(localAccounts) == 0 {
		return map[string]string{}
	}
	usableByID := make(map[int64]bool)
	reasonByID := make(map[int64]string)
	for _, inst := range installations {
		for _, ia := range inst.Accounts {
			acc, ok := accByID[ia.ToolAccountID]
			if !ok || EffectiveAccountBillingTier(acc) != BillingTierLocal {
				continue
			}
			active := activeByAccount[ia.ToolAccountID]
			if okCap, reason := LocalAccountHasCapacity(ia, active); okCap {
				usableByID[ia.ToolAccountID] = true
			} else if reasonByID[ia.ToolAccountID] == "" {
				reasonByID[ia.ToolAccountID] = reason
			}
		}
	}
	out := make(map[string]string)
	usableProv := make(map[string]bool)
	provReason := make(map[string]string)
	for _, acc := range localAccounts {
		prov := canonicalProvider(acc.Provider)
		if usableByID[acc.ID] {
			if prov != "" {
				usableProv[prov] = true
			}
			continue
		}
		reason := reasonByID[acc.ID]
		if reason == "" {
			reason = "unknown_availability"
		}
		out[SubscriptionKey(acc.ID, acc.Provider)] = reason
		if prov != "" && provReason[prov] == "" {
			provReason[prov] = reason
		}
	}
	for prov, reason := range provReason {
		if !usableProv[prov] {
			out[prov] = reason
		}
	}
	return out
}

// QuotaPausedProviders reports free-tier subscriptions paused after a refusal, by quotaFlagKey.
func QuotaPausedProviders(accounts []ToolAccount, now time.Time) map[string]bool {
	out := make(map[string]bool)
	quotas := make(map[string]bool)
	for _, acc := range accounts {
		for _, quota := range PauseKeys(acc.Capabilities) {
			quotas[quota] = true
		}
	}
	for quota := range quotas {
		markQuotaPaused(out, accounts, quota, now)
	}
	return out
}

func markQuotaPaused(out map[string]bool, accounts []ToolAccount, quota string, now time.Time) {
	pausedByProv := make(map[string]bool)
	unpausedByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if accountQuotaPaused(acc, []string{quota}, now) {
			out[quotaFlagKey(SubscriptionKey(acc.ID, acc.Provider), quota)] = true
			if prov != "" {
				pausedByProv[prov] = true
			}
		} else if prov != "" {
			unpausedByProv[prov] = true
		}
	}
	for prov := range pausedByProv {
		if !unpausedByProv[prov] {
			out[quotaFlagKey(prov, quota)] = true
		}
	}
}

func quotaFlagKey(subscription, quota string) string {
	if quota == "" {
		return subscription
	}
	return subscription + "/" + quota
}

// accountQuotaPaused: paused after a refusal, or held by the launch that tries it.
func accountQuotaPaused(acc ToolAccount, scopes []string, now time.Time) bool {
	if EffectiveAccountBillingTier(acc) != BillingTierFree {
		return false
	}
	return ActiveAccountBackoff(acc.Capabilities, scopes, now) != nil ||
		slices.ContainsFunc(holdingQuotas(scopes), func(q string) bool { return TrialHeld(acc.Capabilities, q, now) })
}
