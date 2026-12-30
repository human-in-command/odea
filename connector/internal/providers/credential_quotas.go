package providers

import (
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var (
	_ contract.ReadsCredentialQuotas = (*OpenRouter)(nil)
	_ contract.ReadsCredentialQuotas = (*Mistral)(nil)
)

func (o *OpenRouter) ReadCredentialQuotas(secret contract.AccountSecret) (*contract.Quotas, error) {
	body, err := o.fetch(secret.Reveal())
	if err != nil {
		return nil, err
	}
	return openRouterKeyQuotas(body, time.Now())
}

func openRouterKeyQuotas(body []byte, now time.Time) (*contract.Quotas, error) {
	out := &contract.Quotas{Reliability: contract.Observed}
	if daily, err := OpenRouterQuotas(body, now); err == nil {
		out.Windows = append(out.Windows, daily.Windows...)
	}
	if credit, limited := openRouterCredit(body); limited && credit.Limit > 0 {
		out.Windows = append(out.Windows, contract.Window{Window: "balance USD", Utilization: credit.Remaining, Limit: &credit.Limit})
	}
	if len(out.Windows) == 0 {
		return nil, &contract.Failure{Reason: "OpenRouter gives no limit for this key", Code: apiv3.QuotaReadNoEndpoint}
	}
	return out, nil
}

func (m *Mistral) ReadCredentialQuotas(secret contract.AccountSecret) (*contract.Quotas, error) {
	budget, budgetErr := m.fetch(mistralBudgetURL, "budget", secret.Reveal())
	plan, planErr := m.fetch(mistralSubscriptionURL, "subscription", secret.Reveal())
	return MistralQuotas(budget, budgetErr, plan, planErr)
}
