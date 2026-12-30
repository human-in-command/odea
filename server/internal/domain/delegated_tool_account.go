package domain

type DelegatedToolAccount struct {
	ID                  int64
	Provider            string
	Label               string
	Type                string
	BillingTier         BillingTier
	BillingTierOverride BillingTier
	Allowances          []SubscriptionAllowance
}
