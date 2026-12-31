package domain

import (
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
	case f.Account.ManualOnly, AccountFillingUnknown(f.Account, f.Quotas, f.Now):
		return apiv3.SubscriptionModeManual
	default:
		return apiv3.SubscriptionModeAuto
	}
}

func (f SubscriptionModeFacts) ChoiceWrites(target apiv3.SubscriptionMode) []ToolAccountChoiceWrite {
	var writes []ToolAccountChoiceWrite
	set := func(kind string, enabled bool) {
		writes = append(writes, ToolAccountChoiceWrite{Kind: kind, Enabled: enabled})
	}
	if target == apiv3.SubscriptionModeSuspended {
		if !f.Account.Suspended {
			set(ChoiceSuspended, true)
		}
		return writes
	}
	if f.Account.Suspended {
		set(ChoiceSuspended, false)
	}
	if target == apiv3.SubscriptionModeManual {
		if !f.Account.ManualOnly {
			set(ChoiceManualOnly, true)
		}
		return writes
	}
	if f.Account.ManualOnly {
		set(ChoiceManualOnly, false)
	}
	if AccountFillingUnknown(f.Account, f.Quotas, f.Now) {
		set(ChoiceAutoPick, true)
	}
	return writes
}
