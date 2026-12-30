package contract

type SessionQuotasConsumer interface {
	WireSessionQuotas(read func() *Quotas)
}
