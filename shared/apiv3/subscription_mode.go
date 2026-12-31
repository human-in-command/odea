package apiv3

import "slices"

type SubscriptionMode string

const (
	SubscriptionModeAuto      SubscriptionMode = "auto"
	SubscriptionModeManual    SubscriptionMode = "manual"
	SubscriptionModeSuspended SubscriptionMode = "suspended"
)

func AllSubscriptionModes() []SubscriptionMode {
	return []SubscriptionMode{SubscriptionModeAuto, SubscriptionModeManual, SubscriptionModeSuspended}
}

func (mode SubscriptionMode) Valid() bool {
	return slices.Contains(AllSubscriptionModes(), mode)
}
