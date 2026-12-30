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
	quotas, err := OpenRouterQuotas(body, now)
	if err != nil {
		return nil, &contract.Failure{Reason: "OpenRouter gives no limit for this key", Code: apiv3.QuotaReadNoEndpoint}
	}
	return quotas, nil
}

func (m *Mistral) ReadCredentialQuotas(secret contract.AccountSecret) (*contract.Quotas, error) {
	budget, budgetErr := m.fetch(mistralBudgetURL, "budget", secret.Reveal())
	plan, planErr := m.fetch(mistralSubscriptionURL, "subscription", secret.Reveal())
	return MistralQuotas(budget, budgetErr, plan, planErr)
}
