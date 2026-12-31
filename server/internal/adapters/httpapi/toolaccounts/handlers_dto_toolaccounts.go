package toolaccounts

import (
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// installationAccountStatusPtr converts an installation account status string to a typed pointer,
// returning nil for empty values.
func installationAccountStatusPtr(s string) *apiv3.InstallationAccountStatus {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	status := apiv3.InstallationAccountStatus(s)
	return &status
}

type ToolAccountViewJSON struct {
	ID                    int64                           `json:"id"`
	Provider              string                          `json:"provider"`
	Label                 string                          `json:"label"`
	Type                  string                          `json:"type"`
	BillingTier           domain.BillingTier              `json:"billing_tier"`
	DetectedBillingTier   domain.BillingTier              `json:"detected_billing_tier"`
	BillingTierOverride   *domain.BillingTier             `json:"billing_tier_override"`
	EffectiveBillingTier  domain.BillingTier              `json:"effective_billing_tier"`
	BillingTierOverrideAt *string                         `json:"billing_tier_override_at"`
	PreferredTool         *string                         `json:"preferred_tool"`
	PromptCacheTTL        *apiv3.PromptCacheChoice        `json:"prompt_cache_ttl"`
	Key                   string                          `json:"key"`
	ManualOnly            bool                            `json:"manual_only"`
	Suspended             bool                            `json:"suspended"`
	AutoPick              bool                            `json:"auto_pick"`
	Filling               *float64                        `json:"filling"`
	Saturated             bool                            `json:"saturated"`
	ActiveSessions        int                             `json:"active_sessions"`
	IdleSessions          int                             `json:"idle_sessions"`
	Scopes                map[string]toolAccountScopeJSON `json:"scopes"`
	State                 domain.AccountCreditState       `json:"state"`
	Windows               []apiv3.QuotaWindow             `json:"windows"`
	Quotas                []apiv3.QuotaWindow             `json:"quotas"`
	Installations         []apiv3.Installation            `json:"installations"`
}

func InstallationToJSON(inst domain.Installation) apiv3.Installation {
	out := apiv3.Installation{
		ID:               inst.ID,
		MachineID:        inst.MachineID,
		Machine:          inst.MachineName,
		Tool:             inst.Tool,
		Version:          httpx.NullableStrPtr(inst.Version),
		ToolAccountID:    inst.ToolAccountID,
		Capabilities:     httpx.RawJSONValue(inst.Capabilities),
		MeasuredAt:       httpx.NullableTimeStr(inst.MeasuredAt),
		TestedMinVersion: httpx.NullableStrPtr(inst.TestedMinVersion),
		TestedMaxVersion: httpx.NullableStrPtr(inst.TestedMaxVersion),
		CompatStatus:     apiv3.CompatStatus(inst.CompatStatus),
	}
	if len(inst.Accounts) > 0 {
		accs := make([]apiv3.InstallationAccount, 0, len(inst.Accounts))
		for _, ia := range inst.Accounts {
			accs = append(accs, apiv3.InstallationAccount{
				ToolAccountID:  ia.ToolAccountID,
				Models:         httpx.RawJSONValue(ia.Models),
				MaxSlots:       ia.MaxSlots,
				AvailableSlots: ia.AvailableSlots,
				Available:      ia.Available,
				Status:         installationAccountStatusPtr(ia.Status),
				Warm:           ia.Warm,
				MeasuredAt:     httpx.NullableTimeStr(ia.MeasuredAt),
			})
		}
		out.Accounts = &accs
	}
	return out
}

func QuotaWindowToJSON(q domain.QuotaWindow) apiv3.QuotaWindow {
	return apiv3.QuotaWindow{
		ID:            q.ID,
		ToolAccountID: q.ToolAccountID,
		Scope:         q.Scope,
		Window:        q.WindowName,
		WindowName:    q.WindowName,
		Utilization:   q.Utilization,
		ResetsAt:      httpx.NullableTimeStr(q.ResetsAt),
		MeasuredAt:    q.MeasuredAt.UTC().Format(time.RFC3339Nano),
		Source:        q.Source,
		Reliability:   apiv3.QuotaReliability(q.Reliability),
		Machine:       httpx.NullableStrPtr(q.Machine),
		Level:         domain.QuotaLevelOf(domain.QuotaShare(q.WindowName, q.Utilization)),
		Used:          q.Used,
		Limit:         q.Limit,
	}
}

func ToolAccountViewToJSON(v toolaccountsapp.ToolAccountView) ToolAccountViewJSON {
	quotas := make([]apiv3.QuotaWindow, 0, len(v.Quotas))
	for _, q := range v.Quotas {
		quotas = append(quotas, QuotaWindowToJSON(q))
	}
	insts := make([]apiv3.Installation, 0, len(v.Installations))
	for _, inst := range v.Installations {
		insts = append(insts, InstallationToJSON(inst))
	}
	scopes := make(map[string]toolAccountScopeJSON, len(v.Scopes))
	for sc, sv := range v.Scopes {
		scopes[sc] = toolAccountScopeJSON{
			Filling:   sv.Filling,
			Saturated: sv.Saturated,
		}
	}
	detectedTier := domain.NormalizeBillingTier(v.Account.BillingTier, v.Account.Type)
	effectiveTier := domain.EffectiveBillingTier(detectedTier, v.Account.BillingTierOverride)
	var tierOverride *domain.BillingTier
	if v.Account.BillingTierOverride != "" {
		t := v.Account.BillingTierOverride
		tierOverride = &t
	}
	return ToolAccountViewJSON{
		ID:                    v.Account.ID,
		Provider:              v.Account.Provider,
		Label:                 v.Account.Label,
		Type:                  v.Account.Type,
		BillingTier:           effectiveTier,
		DetectedBillingTier:   detectedTier,
		BillingTierOverride:   tierOverride,
		EffectiveBillingTier:  effectiveTier,
		BillingTierOverrideAt: httpx.NullableTimeStr(v.Account.BillingTierOverrideAt),
		PreferredTool:         httpx.NullableStrPtr(v.Account.PreferredTool),
		PromptCacheTTL:        httpx.PromptCacheChoicePtr(v.Account.PromptCacheTTL),
		Key:                   v.Account.Key,
		ManualOnly:            v.Account.ManualOnly,
		Suspended:             v.Account.Suspended,
		AutoPick:              v.Account.AutoPick,
		Filling:               v.Filling,
		Saturated:             v.Saturated,
		ActiveSessions:        v.ActiveSessions,
		IdleSessions:          v.IdleSessions,
		Scopes:                scopes,
		State:                 v.State,
		Windows:               quotas,
		Quotas:                quotas,
		Installations:         insts,
	}
}

type toolAccountScopeJSON struct {
	Filling   *float64 `json:"filling"`
	Saturated bool     `json:"saturated"`
}
