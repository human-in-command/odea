package contract

import "odea/shared/apiv3"

type Provider interface {
	Name() string
	Label() string
	MachineAccounts() ([]LocalAccount, error)
	Identifier(c LocalAccount) string // never a token nor its fingerprint; "": none
}

type ReadsQuotas interface {
	ReadQuotas(c LocalAccount) (*Quotas, error)
	ReadQuotasCondition(c LocalAccount) string
}

type ReadsQuotasWithCode interface {
	ReadQuotasConditionCode(c LocalAccount) apiv3.QuotaReadCode
}
