package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func EndedRefusal(label, provider, tool string) *Refusal {
	name := strings.TrimSpace(label)
	if name == "" {
		name = strings.TrimSpace(provider)
	}
	if name == "" {
		name = strings.TrimSpace(tool)
	}
	return Conflict(
		apiv3.CodeAccountEnded,
		fmt.Sprintf("Subscription %q has ended: Odea never launches or switches sessions on an ended subscription.", name),
		"Pick another active subscription.",
	)
}

func WithoutEndedAccounts(accounts []ToolAccount) []ToolAccount {
	hasEnded := false
	for _, acc := range accounts {
		if acc.EndedAt != nil {
			hasEnded = true
			break
		}
	}
	if !hasEnded {
		return accounts
	}
	out := make([]ToolAccount, 0, len(accounts))
	for _, acc := range accounts {
		if acc.EndedAt == nil {
			out = append(out, acc)
		}
	}
	return out
}

func WithoutEndedInstallations(insts []Installation, accounts []ToolAccount) []Installation {
	ended := endedAccountIDSet(accounts)
	if len(ended) == 0 {
		return insts
	}
	out := make([]Installation, 0, len(insts))
	for _, inst := range insts {
		if next, keep := stripEndedFromInstallation(inst, ended); keep {
			out = append(out, next)
		}
	}
	return out
}

func endedAccountIDSet(accounts []ToolAccount) map[int64]bool {
	var ended map[int64]bool
	for _, acc := range accounts {
		if acc.EndedAt == nil {
			continue
		}
		if ended == nil {
			ended = make(map[int64]bool)
		}
		ended[acc.ID] = true
	}
	return ended
}

func stripEndedFromInstallation(inst Installation, ended map[int64]bool) (Installation, bool) {
	if len(inst.Accounts) == 0 {
		if inst.ToolAccountID != nil && ended[*inst.ToolAccountID] {
			return inst, false
		}
		return inst, true
	}
	kept := make([]InstallationAccount, 0, len(inst.Accounts))
	for _, ia := range inst.Accounts {
		if !ended[ia.ToolAccountID] {
			kept = append(kept, ia)
		}
	}
	if len(kept) == 0 {
		return inst, false
	}
	inst.Accounts = kept
	if inst.ToolAccountID != nil && ended[*inst.ToolAccountID] {
		id := kept[0].ToolAccountID
		inst.ToolAccountID = &id
	}
	return inst, true
}

func CheckAccountNotEnded(accountID int64, tool string, accounts []ToolAccount) (refusal *Refusal, known bool) {
	acc, known := indexToolAccounts(accounts)[accountID]
	if !known {
		return nil, false
	}
	if acc.EndedAt != nil {
		return EndedRefusal(acc.Label, acc.Provider, tool), true
	}
	return nil, true
}
