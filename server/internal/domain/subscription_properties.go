package domain

import "time"

type SubscriptionProperties struct {
	Remainder  RemainderProperty
	ReturnTime ReturnTimeProperty
	Price      PriceProperty
	RunsOn     RunsOnProperty
	Choice     ChoiceProperty
	Retention  RetentionProperty
}

func PropertiesOf(acc ToolAccount, windows []QuotaWindow, now time.Time) SubscriptionProperties {
	out := standingProperties(acc)
	shareRead, shareless := false, false
	for _, window := range windows {
		if window.ToolAccountID != acc.ID {
			continue
		}
		if window.ResetsAt != nil && now.Before(*window.ResetsAt) && window.Source != QuotaSourceBackoff {
			out.ReturnTime = ReturnTimeKnown
		}
		if window.Source == QuotaSourceOutOfCredit || window.Source == QuotaSourceBackoff {
			continue
		}
		if window.Utilization == nil {
			shareless = shareless || window.ResetsAt != nil
		} else if *window.Utilization < 100 || window.ResetsAt == nil || now.Before(*window.ResetsAt) {
			shareRead = true
		}
	}
	if RemainderReadable(acc, shareRead, shareless) {
		out.Remainder = RemainderIsReadable
	}
	return out
}

func standingProperties(acc ToolAccount) SubscriptionProperties {
	out := SubscriptionProperties{
		Remainder: RemainderIsNotReadable, ReturnTime: ReturnTimeNotKnown,
		Price: PricePaid, RunsOn: RunsOnProvider, Choice: ChoiceAutomatic, Retention: RetentionNotGuaranteed,
	}
	switch EffectiveAccountBillingTier(acc) {
	case BillingTierFree:
		out.Price = PriceFree
	case BillingTierLocal:
		out.Price, out.RunsOn = PriceFree, RunsOnMachine
	}
	if acc.ManualOnly {
		out.Choice = ChoiceManual
	}
	if accountZDR(acc) {
		out.Retention = RetentionGuaranteed
	}
	return out
}
