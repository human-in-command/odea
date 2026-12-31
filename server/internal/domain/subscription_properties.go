package domain

import "time"

type (
	RemainderProperty  string
	ReturnTimeProperty string
	PriceProperty      string
	RunsOnProperty     string
	ChoiceProperty     string
	RetentionProperty  string
)

const (
	RemainderIsReadable    RemainderProperty  = "readable"
	RemainderIsNotReadable RemainderProperty  = "not_readable"
	ReturnTimeKnown        ReturnTimeProperty = "known"
	ReturnTimeNotKnown     ReturnTimeProperty = "not_known"
	PricePaid              PriceProperty      = "paid"
	PriceFree              PriceProperty      = "free"
	RunsOnMachine          RunsOnProperty     = "machine"
	RunsOnProvider         RunsOnProperty     = "provider"
	ChoiceAutomatic        ChoiceProperty     = "automatic"
	ChoiceManual           ChoiceProperty     = "manual"
	RetentionGuaranteed    RetentionProperty  = "guaranteed"
	RetentionNotGuaranteed RetentionProperty  = "not_guaranteed"
)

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
