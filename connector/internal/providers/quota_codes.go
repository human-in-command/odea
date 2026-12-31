package providers

import (
	"os"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func (a *Anthropic) ReadQuotasCondition(c contract.LocalAccount) string {
	if isAPIAccount(c) {
		reason, _ := a.apiAccounts().quotaCondition(c)
		return reason
	}
	if a.DisableStoredLoginQuota {
		if a.SessionQuotas == nil {
			return "no Claude Code status line quota source"
		}
		if q := a.SessionQuotas(); q == nil || len(q.Windows) == 0 {
			return "no recent Claude Code status line rate limit reported"
		}
		return ""
	}
	if r := a.reconnection(c); r != "" {
		return r
	}
	if !machine.IsRegularFile(machine.Expand(valueOr(c.Conf.CredentialsPath, a.credentialsPath()))) {
		return "Claude credentials not found (~/.claude/.credentials.json)"
	}
	return ""
}

// ReadQuotasConditionCode returns the structured code when ReadQuotasCondition refuses.
func (a *Anthropic) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if isAPIAccount(c) {
		_, code := a.apiAccounts().quotaCondition(c)
		return code
	}
	if a.ReadQuotasCondition(c) != "" {
		if a.DisableStoredLoginQuota {
			return apiv3.QuotaReadNoRecentRateLimit
		}
		return apiv3.QuotaReadAuthFailed
	}
	return ""
}

func (z *Zai) ReadQuotasCondition(c contract.LocalAccount) string {
	path := valueOr(c.Conf.ZcodeCredentialsPath, z.zcodeCredentials)
	if _, err := os.Stat(machine.Expand(path)); path == "" || err != nil {
		return "ZCode vault not found (" + path + ")"
	}
	return ""
}

// ReadQuotasConditionCode returns the structured code when ReadQuotasCondition refuses.
func (z *Zai) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if z.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadAuthFailed
	}
	return ""
}
