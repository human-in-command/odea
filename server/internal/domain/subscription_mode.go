package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type SubscriptionModeFacts struct {
	Account ToolAccount
	Quotas  []QuotaWindow
	Now     time.Time
}

func (f SubscriptionModeFacts) Mode() apiv3.SubscriptionMode {
	switch {
	case f.Account.Suspended:
		return apiv3.SubscriptionModeSuspended
	case f.Account.ManualOnly, f.unmeasuredFree() && !f.Account.AutoPick:
		return apiv3.SubscriptionModeManual
	default:
		return apiv3.SubscriptionModeAuto
	}
}

func (f SubscriptionModeFacts) ChoiceWrites(target apiv3.SubscriptionMode) []ToolAccountChoiceWrite {
	if f.Mode() == target {
		return nil
	}
	if target == apiv3.SubscriptionModeSuspended {
		return []ToolAccountChoiceWrite{{Kind: ChoiceSuspended, Enabled: true}}
	}
	var writes []ToolAccountChoiceWrite
	if f.Account.Suspended {
		writes = append(writes, ToolAccountChoiceWrite{Kind: ChoiceSuspended})
	}
	free := f.unmeasuredFree()
	if target == apiv3.SubscriptionModeManual {
		switch {
		case free && f.Account.AutoPick:
			writes = append(writes, ToolAccountChoiceWrite{Kind: ChoiceAutoPick})
		case !free && !f.Account.ManualOnly:
			writes = append(writes, ToolAccountChoiceWrite{Kind: ChoiceManualOnly, Enabled: true})
		}
		return writes
	}
	if f.Account.ManualOnly {
		writes = append(writes, ToolAccountChoiceWrite{Kind: ChoiceManualOnly})
	}
	if free && !f.Account.AutoPick {
		writes = append(writes, ToolAccountChoiceWrite{Kind: ChoiceAutoPick, Enabled: true})
	}
	return writes
}

func (f SubscriptionModeFacts) unmeasuredFree() bool {
	if EffectiveAccountBillingTier(f.Account) != BillingTierFree || IsAPIAccount(f.Account) {
		return false
	}
	open := slices.ContainsFunc(f.Quotas, func(window QuotaWindow) bool {
		return window.ToolAccountID == f.Account.ID && (window.ResetsAt == nil || window.ResetsAt.After(f.Now))
	})
	return !open && !FillingKnown(f.Account, f.Quotas, f.Now)
}
