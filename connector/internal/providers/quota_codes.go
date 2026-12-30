package providers

import (
	"os"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/claude"
	"odea/shared/apiv3"
)

// ReadQuotasCondition reports why quota reading is skipped when no optional
// quota_url is configured.
func (o *OpenCodeZen) ReadQuotasCondition(c contract.LocalAccount) string {
	if valueOr(c.Conf.QuotaURL, o.quotaURL()) == "" {
		return "OpenCode Zen Free does not expose a quota endpoint (optional quota_url not configured)"
	}
	return ""
}

// ReadQuotasConditionCode returns the structured code when ReadQuotasCondition refuses.
func (o *OpenCodeZen) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if o.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadNoEndpoint
	}
	return ""
}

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
	if r := claudeReconnection(c); r != "" {
		return r
	}
	if !machine.IsRegularFile(machine.Expand(valueOr(c.Conf.CredentialsPath, claude.Credentials))) {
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
