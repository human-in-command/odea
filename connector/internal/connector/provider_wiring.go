package connector

import (
	"slices"

	"odea/connector/internal/contract"
)

func wireProvider(provider contract.Provider, registry []contract.Tool, journal func(string), storedLoginQuota bool) {
	if consumer, ok := provider.(contract.JournalConsumer); ok {
		consumer.WireJournal(journal)
	}
	if policy, ok := provider.(contract.StoredLoginQuotaPolicy); ok {
		policy.SetStoredLoginQuota(storedLoginQuota)
	}
	if consumer, ok := provider.(contract.SessionQuotasConsumer); ok {
		consumer.WireSessionQuotas(sessionQuotasFor(registry, provider.Name()))
	}
	if consumer, ok := provider.(contract.PlanQuotasConsumer); ok {
		consumer.WirePlanQuotas(planQuotasFor(registry, provider.Name()))
	}
	if consumer, ok := provider.(contract.LoginReaderConsumer); ok {
		reader, _ := toolServing[contract.LoginReader](registry, provider.Name())
		consumer.WireLoginReader(reader)
	}
	if consumer, ok := provider.(contract.CLIAccountReaderConsumer); ok {
		reader, _ := toolServing[contract.CLIAccountReader](registry, provider.Name())
		consumer.WireCLIAccountReader(reader)
	}
}

// toolServing: the first tool with the capability T that serves `provider`.
func toolServing[T interface{ Providers() []string }](registry []contract.Tool, provider string) (T, bool) {
	for _, tool := range registry {
		if capable, ok := tool.(T); ok && slices.Contains(capable.Providers(), provider) {
			return capable, true
		}
	}
	var none T
	return none, false
}

// sessionQuotasFor: session-reported plan quotas (contract.SessionQuotas) from
// a tool serving `provider`, resolved here so `internal/providers` does not
// import tool adapters.
func sessionQuotasFor(registry []contract.Tool, provider string) func() *contract.Quotas {
	if tool, ok := toolServing[contract.SessionQuotas](registry, provider); ok {
		return tool.ReadSessionQuotas
	}
	return nil
}

// planQuotasFor: the on-demand plan reader (contract.PlanQuotas) of a tool
// serving `provider`.
func planQuotasFor(registry []contract.Tool, provider string) contract.PlanQuotas {
	tool, _ := toolServing[contract.PlanQuotas](registry, provider)
	return tool
}
