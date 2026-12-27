package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Odea spreads launches by how full each subscription is: one whose filling it does not
// know how to read is never picked by itself. It runs when someone names its tool or its
// model. A reading that is only missing for now (new installation, connector restarted,
// expired login) takes nothing out: a read failure must not stop the launches. A
// reading that gives a reset and no share used leaves the filling unknown.

var readProviders = map[string]bool{
	"anthropic":  true,
	"google":     true,
	"zai":        true,
	"cursor":     true,
	"openrouter": true,
}

// FillingKnown reports whether Odea knows how to read how full an account is: its
// provider is read, its connector declares that it reads it, or a reading came. A window
// read as full says nothing once it was reset: some tools only report the wall.
func FillingKnown(acc ToolAccount, windows []QuotaWindow, now time.Time) bool {
	if acc.Type != "api" && readProviders[strings.ToLower(strings.TrimSpace(acc.Provider))] {
		return true
	}
	shareless := false
	for _, w := range windows {
		if w.ToolAccountID != acc.ID {
			continue
		}
		if w.Utilization == nil {
			shareless = shareless || w.ResetsAt != nil
		} else if *w.Utilization < 100 || w.ResetsAt == nil || now.Before(*w.ResetsAt) {
			return true
		}
	}
	return !shareless && declaresQuotaReading(acc.Capabilities)
}

func declaresQuotaReading(capabilities []byte) bool {
	_, present := ReadCapabilities(capabilities).Present[quotaReadCapKey]
	return present
}

// AccountFillingUnknown keeps unmeasured paid subscriptions and explicit-only
// (API-key) accounts out of automatic choice (#2323, #2324).
func AccountFillingUnknown(acc ToolAccount, totalAccounts int, quotas []QuotaWindow, now time.Time) bool {
	if IsAccountExplicitOnly(acc) {
		return true
	}
	tier := EffectiveAccountBillingTier(acc)
	if tier == BillingTierLocal {
		return false
	}
	if tier == BillingTierFree && acc.AutoPick {
		return false
	}
	if FillingKnown(acc, quotas, now) {
		return false
	}
	if totalAccounts == 1 && acc.Type != AccountTypeAPI {
		return false
	}
	return true
}

// UnknownFillings marks each subscription whose filling is unknown.
func UnknownFillings(accounts []ToolAccount, quotas []QuotaWindow, now time.Time) map[string]bool {
	out := make(map[string]bool)
	if len(accounts) == 0 {
		return out
	}
	for _, t := range ActiveModelCatalog().Tools {
		if prov := strings.ToLower(strings.TrimSpace(t.NativeProvider)); prov != "" {
			out[prov] = !readProviders[prov]
		}
	}
	unknownByProv := make(map[string]bool)
	knownByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if AccountFillingUnknown(acc, len(accounts), quotas, now) {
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
