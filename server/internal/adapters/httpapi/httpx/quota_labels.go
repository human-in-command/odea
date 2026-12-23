package httpx

import (
	"strings"

	"odea/server/internal/domain"
)

func NormalizeReliability(rel string) string {
	switch strings.ToLower(strings.TrimSpace(rel)) {
	case "officiel", "official":
		return "official"
	case "observe", "observed":
		return "observed"
	case "suppose", "assumed":
		return "assumed"
	default:
		return strings.TrimSpace(rel)
	}
}

func QuotaUnit(window string) string {
	low := strings.ToLower(strings.TrimSpace(window))
	if strings.HasPrefix(low, "solde") || strings.HasPrefix(low, "balance") {
		return "amount"
	}
	return "percent"
}

func ProviderDisplayLabel(provider string) string {
	return domain.ProviderDisplayName(provider)
}
