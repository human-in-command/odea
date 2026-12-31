package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

func KeyUnusable(acc ToolAccount) bool {
	_, _, failed := CredentialFailure(acc.CredentialState)
	return failed && acc.CredentialCustody == CredentialCustodyOdeaManaged
}

func UnusableKeyAccounts(accounts []ToolAccount) map[string]bool {
	marked := make([]ToolAccount, len(accounts))
	for i, acc := range accounts {
		acc.Suspended = KeyUnusable(acc)
		marked[i] = acc
	}
	return SuspendedAccounts(marked)
}

func UnusableKeyRefusal(acc ToolAccount) *Refusal {
	_, reason, _ := CredentialFailure(acc.CredentialState)
	cause, whatToDo := accessCause(reason)
	code := apiv3.CodeAccountCredentialUnavailable
	if acc.CredentialState == CredentialStateExhausted {
		code = apiv3.CodeAccountExhausted
	}
	return Conflict(code,
		fmt.Sprintf("Subscription %q (%s) cannot be used: %s.", acc.Label, acc.Provider, cause),
		whatToDo,
	)
}

func firstUnusableKey(candidates []accountCandidate) *Refusal {
	for _, candidate := range candidates {
		if KeyUnusable(candidate.acc) {
			return UnusableKeyRefusal(candidate.acc)
		}
	}
	return nil
}

func UnusableKeyAmong(insts []Installation, accounts []ToolAccount) *Refusal {
	byID := indexToolAccounts(accounts)
	for _, inst := range insts {
		for _, link := range inst.Accounts {
			if acc := byID[link.ToolAccountID]; KeyUnusable(acc) {
				return UnusableKeyRefusal(acc)
			}
		}
		if inst.ToolAccountID != nil {
			if acc := byID[*inst.ToolAccountID]; KeyUnusable(acc) {
				return UnusableKeyRefusal(acc)
			}
		}
	}
	return nil
}
