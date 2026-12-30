package providers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	openAIModelsURL    = "https://api.openai.com/v1/models"
	anthropicModelsURL = "https://api.anthropic.com/v1/models?limit=1"
	googleModelsURL    = "https://generativelanguage.googleapis.com/v1beta/models?pageSize=1"
	mistralModelsURL   = "https://api.mistral.ai/v1/models"
	xaiModelsURL       = "https://api.x.ai/v1/models"
)

var (
	_ contract.ProbesCredential = (*OpenAI)(nil)
	_ contract.ProbesCredential = (*Anthropic)(nil)
	_ contract.ProbesCredential = (*Google)(nil)
	_ contract.ProbesCredential = (*Mistral)(nil)
	_ contract.ProbesCredential = (*XAI)(nil)
	_ contract.ProbesCredential = (*OpenRouter)(nil)
)

type keyRequest func(address string, headers map[string]string) (int, []byte, error)

func sendKeyRequest(address string, headers map[string]string) (int, []byte, error) {
	status, body, _, err := api.RequestHeaders(http.MethodGet, address, nil, headers, HTTPTimeout, nil)
	return status, body, err
}

func bearer(secret contract.AccountSecret) map[string]string {
	return map[string]string{"Authorization": "Bearer " + secret.Reveal(), "User-Agent": Agent}
}

func (*OpenAI) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeKey(sendKeyRequest, openAIModelsURL, bearer(secret))
}

func (*Mistral) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeKey(sendKeyRequest, mistralModelsURL, bearer(secret))
}

func (*XAI) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeKey(sendKeyRequest, xaiModelsURL, bearer(secret))
}

func (*Anthropic) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeKey(sendKeyRequest, anthropicModelsURL, map[string]string{
		"x-api-key": secret.Reveal(), "anthropic-version": "2023-06-01", "User-Agent": Agent,
	})
}

func (*Google) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeKey(sendKeyRequest, googleModelsURL, map[string]string{"x-goog-api-key": secret.Reveal(), "User-Agent": Agent})
}

func (*OpenRouter) ProbeCredential(secret contract.AccountSecret) contract.CredentialProbe {
	return probeOpenRouterKey(sendKeyRequest, secret)
}

func probeKey(send keyRequest, address string, headers map[string]string) contract.CredentialProbe {
	status, body, err := send(address, headers)
	return judgeKeyAnswer(status, body, err)
}

func probeOpenRouterKey(send keyRequest, secret contract.AccountSecret) contract.CredentialProbe {
	status, body, err := send(OpenRouterKeyInfo, bearer(secret))
	probe := judgeKeyAnswer(status, body, err)
	if probe.Status != apiv3.CredentialProbeValid {
		return probe
	}
	credit, limited := openRouterCredit(body)
	if !limited {
		return probe
	}
	probe.Balance = &apiv3.CredentialBalance{Amount: credit.Remaining, Currency: "USD"}
	if credit.Limit > 0 && credit.Remaining <= 0 {
		probe.Status, probe.Detail = apiv3.CredentialProbeExhausted, "the spending limit of the key is reached"
	}
	return probe
}

func judgeKeyAnswer(status int, body []byte, err error) contract.CredentialProbe {
	switch {
	case err != nil:
		return contract.CredentialProbe{Status: apiv3.CredentialProbeTransientError, Detail: "provider unreachable"}
	case status == http.StatusOK:
		return contract.CredentialProbe{Status: apiv3.CredentialProbeValid, Detail: "key accepted by the provider"}
	case status == http.StatusUnauthorized || status == http.StatusForbidden || refusedByReason(body):
		return contract.CredentialProbe{Status: apiv3.CredentialProbeRefused, Detail: fmt.Sprintf("key refused by the provider (HTTP %d)", status)}
	case status == http.StatusPaymentRequired:
		return contract.CredentialProbe{Status: apiv3.CredentialProbeExhausted, Detail: "no credit left on the key"}
	default:
		return contract.CredentialProbe{Status: apiv3.CredentialProbeTransientError, Detail: fmt.Sprintf("provider: HTTP %d", status)}
	}
}

func refusedByReason(body []byte) bool {
	var answer struct {
		Error struct {
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return false
	}
	for _, detail := range answer.Error.Details {
		if strings.EqualFold(detail.Reason, "API_KEY_INVALID") {
			return true
		}
	}
	return false
}

type openRouterKeyCredit struct {
	Limit     float64
	Remaining float64
}

func openRouterCredit(body []byte) (openRouterKeyCredit, bool) {
	var answer struct {
		Data struct {
			Limit     *float64 `json:"limit"`
			Remaining *float64 `json:"limit_remaining"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Data.Limit == nil || answer.Data.Remaining == nil {
		return openRouterKeyCredit{}, false
	}
	return openRouterKeyCredit{Limit: *answer.Data.Limit, Remaining: *answer.Data.Remaining}, true
}
