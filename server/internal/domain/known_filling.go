package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Odea spreads launches by how full each subscription is: one whose filling it does not
// know is not picked by itself while it knows that of another. It runs when someone names
// its tool or its model. A reading that gives a reset and no share used leaves it unknown.

// FillingKnown reports whether Odea knows how to read how full an account is. A window
// read as full says nothing once it was reset: some tools only report the wall.
func FillingKnown(acc ToolAccount, windows []QuotaWindow, now time.Time) bool {
	return PropertiesOf(acc, windows, now).Remainder == RemainderIsReadable
}

func declaresQuotaReading(capabilities []byte) bool {
	_, present := ReadCapabilities(capabilities).Present[quotaReadCapKey]
	return present
}

// AccountFillingUnknown keeps unmeasured paid subscriptions out of automatic
// choice; an API-key account follows its Manual or Auto mode alone (#2323).
func AccountFillingUnknown(acc ToolAccount, quotas []QuotaWindow, now time.Time) bool {
	tier := EffectiveAccountBillingTier(acc)
	if tier == BillingTierLocal || IsAPIAccount(acc) {
		return false
	}
	if tier == BillingTierFree && acc.AutoPick {
		return false
	}
	return !FillingKnown(acc, quotas, now)
}

func countsAsKnown(acc ToolAccount, quotas []QuotaWindow, now time.Time) bool {
	if acc.ManualOnly || acc.Suspended || acc.EndedAt != nil {
		return false
	}
	if _, _, failed := CredentialFailure(acc.CredentialState); failed && acc.CredentialCustody == CredentialCustodyOdeaManaged {
		return false
	}
	return FillingKnown(acc, quotas, now)
}

func AccountsOn(insts []Installation, accounts []ToolAccount) []ToolAccount {
	return slices.DeleteFunc(slices.Clone(accounts), func(acc ToolAccount) bool {
		return !slices.ContainsFunc(insts, func(inst Installation) bool {
			if len(inst.Accounts) == 0 && inst.ToolAccountID == nil {
				return InstallationProvider(inst, nil) == canonicalProvider(acc.Provider)
			}
			return inst.ToolAccountID != nil && *inst.ToolAccountID == acc.ID ||
				slices.ContainsFunc(inst.Accounts, func(linked InstallationAccount) bool { return linked.ToolAccountID == acc.ID })
		})
	})
}

// UnknownFillings marks each subscription whose filling is unknown.
func UnknownFillings(accounts []ToolAccount, quotas []QuotaWindow, now time.Time) map[string]bool {
	out := make(map[string]bool)
	if !slices.ContainsFunc(accounts, func(acc ToolAccount) bool { return countsAsKnown(acc, quotas, now) }) {
		return out
	}
	for _, t := range ActiveModelCatalog().Tools {
		if prov := strings.ToLower(strings.TrimSpace(t.NativeProvider)); prov != "" {
			out[prov] = true
		}
	}
	unknownByProv := make(map[string]bool)
	knownByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if AccountFillingUnknown(acc, quotas, now) {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
			if prov != "" {
				unknownByProv[prov] = true
			}
		} else if prov != "" {
			knownByProv[prov] = true
		}
	}
	for prov := range unknownByProv {
		if !knownByProv[prov] {
			out[prov] = true
		} else {
			delete(out, prov)
		}
	}
	for prov := range knownByProv {
		delete(out, prov)
	}
	return out
}

// FirstPickable is the installation taken when no model of the level can be: the first one
// Odea may pick by itself; -1 for none. keptOut lists the subscriptions (keyed by
// SubscriptionKey or provider) only a named tool takes.
func FirstPickable(insts []Installation, accounts []ToolAccount, keptOut map[string]bool) int {
	byID := indexToolAccounts(accounts)
	accountKeptOut := func(id int64, prov string) bool {
		return keptOut[SubscriptionKey(id, prov)] || keptOut[prov]
	}
	for i, inst := range insts {
		if len(inst.Accounts) > 0 {
			pickable := false
			for _, ia := range inst.Accounts {
				prov := canonicalProvider(ia.Provider)
				if acc, ok := byID[ia.ToolAccountID]; ok {
					prov = canonicalProvider(acc.Provider)
				}
				if !accountKeptOut(ia.ToolAccountID, prov) {
					pickable = true
					break
				}
			}
			if pickable {
				return i
			}
			continue
		}
		if inst.ToolAccountID != nil {
			prov := InstallationProvider(inst, accounts)
			if accountKeptOut(*inst.ToolAccountID, prov) {
				continue
			}
			return i
		}
		if keptOut[InstallationProvider(inst, accounts)] {
			continue
		}
		return i
	}
	return -1
}

// NothingPickable refuses a launch that names no tool, where Odea may pick none.
func NothingPickable(machine string) *Refusal {
	return InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("Odea picks none of the subscriptions usable on machine %q by itself: it cannot read how full they are, or a company supervises them and the launch is for no known project.", machine),
		"Name the tool to use ('tool').",
		apiv3.FieldProblem{Name: "tool", Problem: "required"},
	)
}
