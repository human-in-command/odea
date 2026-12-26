package domain

import (
	"strings"
	"time"
)

// ChoiceOf reads who chose a launch's tool and model from the recorded choice:
// Odea only when it says so, the requester otherwise (older parameters carry
// none).
func ChoiceOf(recorded string) string {
	if recorded == ChoiceOdea {
		return ChoiceOdea
	}
	return ChoiceRequester
}

// HandoffLaunchChoice says who chose a successor's tool and model when the
// handoff is requested: the requester as soon as it named a tool or a model, Odea
// when the level arbitration did. The same fact as for a launch, so that a first
// turn failing on the successor falls back to the next subscription.
func HandoffLaunchChoice(namesExplicitChoice bool) string {
	if namesExplicitChoice {
		return ChoiceRequester
	}
	return ChoiceOdea
}

// StoredChoiceNeedsArbitration reports whether a handoff's stored setup must be
// arbitrated again when it is replayed: it came from the arbitration, and its
// subscription has been set aside since (suspended, or paused after a refusal).
// When accountID is known, that subscription decides alone; otherwise its
// provider does. A setup the requester imposed is kept as it is; the launch
// checks refuse it.
func StoredChoiceNeedsArbitration(choice string, accountID *int64, provider string, accounts []ToolAccount, now time.Time) bool {
	if choice != ChoiceOdea {
		return false
	}
	if accountID != nil && *accountID > 0 {
		if acc, ok := indexToolAccounts(accounts)[*accountID]; ok {
			return acc.Suspended || accountQuotaPaused(acc, now)
		}
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		return false
	}
	return SuspendedProviders(accounts)[prov] || QuotaPausedProviders(accounts, now)[prov]
}
