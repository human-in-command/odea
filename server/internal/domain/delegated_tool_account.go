package domain

import "odea/shared/apiv3"

type DelegatedToolAccount struct {
	ID                  int64
	Provider            string
	Label               string
	Type                string
	BillingTier         BillingTier
	BillingTierOverride BillingTier
	AtZero              apiv3.AtZero
	Allowances          []SubscriptionAllowance
}
