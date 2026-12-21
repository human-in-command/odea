package httpx

import (
	"strings"
	"unicode/utf8"

	"odea/server/internal/domain"
)

func NormalizeQuotaWindow(window string) string {
	return domain.NormalizeQuotaWindow(window)
}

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
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic":
		return "Claude"
	case "openai":
		return "OpenAI"
	case "google":
		return "Google"
	case "zai":
		return "Z.AI"
	case "openrouter":
		return "OpenRouter"
	case "cursor":
		return "Cursor"
	default:
		if provider == "" {
			return ""
		}
		first, size := utf8.DecodeRuneInString(provider)
		return strings.ToUpper(string(first)) + provider[size:]
	}
}
