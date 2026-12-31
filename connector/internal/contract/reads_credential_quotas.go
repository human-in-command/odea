package contract

type ReadsCredentialQuotas interface {
	ReadCredentialQuotas(secret AccountSecret) (*Quotas, error)
}
