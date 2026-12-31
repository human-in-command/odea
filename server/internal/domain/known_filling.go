package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// A window read as full says nothing once it was reset:
// some tools only report the wall.
func FillingKnown(acc ToolAccount, windows []QuotaWindow, now time.Time) bool {
	return PropertiesOf(acc, windows, now).Remainder == RemainderIsReadable
}

func declaresQuotaReading(capabilities []byte) bool {
	_, present := ReadCapabilities(capabilities).Present[quotaReadCapKey]
	return present
}

func AccountFillingUnknown(acc ToolAccount, quotas []QuotaWindow, now time.Time) bool {
	if acc.AutoPick {
		return false
	}
	props := PropertiesOf(acc, quotas, now)
	return props.RunsOn == RunsOnProvider && props.Remainder == RemainderIsNotReadable
}

func countsAsKnown(acc ToolAccount, quotas []QuotaWindow, now time.Time) bool {
	if acc.ManualOnly || BillsAtZero(acc) || acc.Suspended || acc.EndedAt != nil {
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

func NothingPickable(machine string) *Refusal {
	return InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("Odea picks none of the subscriptions usable on machine %q by itself: it cannot read how full they are, or a company supervises them and the launch is for no known project.", machine),
		"Name the tool to use ('tool').",
		apiv3.FieldProblem{Name: "tool", Problem: "required"},
	)
}
