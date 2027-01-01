package apiv3

import "strings"

// QuotaReadCode is the canonical, structured reason code explaining why an
// account's quotas could not be read or are not measured by a connector.
type QuotaReadCode string

const (
	// The provider adapter does not read quotas (Mistral, for one).
	QuotaReadUnmeasured QuotaReadCode = "unmeasured"
	QuotaReadNoEndpoint QuotaReadCode = "no_endpoint"
	// Codex reports no rate limit until a turn emits account/rateLimits/updated.
	QuotaReadNoRecentRateLimit QuotaReadCode = "no_recent_rate_limit"
	QuotaReadNoMachine         QuotaReadCode = "no_machine"
	QuotaReadRateLimited       QuotaReadCode = "rate_limited"
	QuotaReadAuthFailed        QuotaReadCode = "auth_failed"
	QuotaReadReadFailed        QuotaReadCode = "read_failed"
)

func NormalizeQuotaReadCode(raw string) QuotaReadCode {
	switch QuotaReadCode(strings.ToLower(strings.TrimSpace(raw))) {
	case QuotaReadUnmeasured:
		return QuotaReadUnmeasured
	case QuotaReadNoEndpoint:
		return QuotaReadNoEndpoint
	case QuotaReadNoRecentRateLimit:
		return QuotaReadNoRecentRateLimit
	case QuotaReadNoMachine:
		return QuotaReadNoMachine
	case QuotaReadRateLimited:
		return QuotaReadRateLimited
	case QuotaReadAuthFailed:
		return QuotaReadAuthFailed
	case QuotaReadReadFailed:
		return QuotaReadReadFailed
	default:
		return ""
	}
}
