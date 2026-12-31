package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type ownerToolAccountRow struct {
	ID                    int64                `json:"id"`
	OwnerUserID           int64                `json:"owner_user_id"`
	Provider              string               `json:"provider"`
	Label                 string               `json:"label"`
	Type                  string               `json:"type"`
	BillingTier           domain.BillingTier   `json:"billing_tier"`
	BillingTierOverride   domain.BillingTier   `json:"billing_tier_override"`
	BillingTierOverrideAt *time.Time           `json:"billing_tier_override_at"`
	PreferredTool         string               `json:"preferred_tool"`
	PromptCacheTTL        domain.CacheWriteTTL `json:"prompt_cache_ttl"`
	Capabilities          json.RawMessage      `json:"capabilities"`
	Key                   string               `json:"key"`
	CreatedAt             time.Time            `json:"created_at"`
	ManualOnly            bool                 `json:"manual_only"`
	Suspended             bool                 `json:"suspended"`
	Resumed               bool                 `json:"resumed"`
	ZDR                   domain.ZDRMark       `json:"zdr"`
	Supervised            bool                 `json:"supervised"`
	AutoPickState         string               `json:"auto_pick_state"`

	AccessMode        domain.AccessMode        `json:"access_mode"`
	CredentialCustody domain.CredentialCustody `json:"credential_custody"`
	CredentialState   domain.CredentialState   `json:"credential_state"`

	SwitchesSessionsSince *time.Time `json:"switches_sessions_since"`
	accountReadings
}

type ownerQuotaRow struct {
	ID            int64      `json:"id"`
	ToolAccountID int64      `json:"tool_account_id"`
	Scope         string     `json:"scope"`
	WindowName    string     `json:"window_name"`
	Utilization   *float64   `json:"utilization"`
	ResetsAt      *time.Time `json:"resets_at"`
	MeasuredAt    time.Time  `json:"measured_at"`
	Source        string     `json:"source"`
	Reliability   string     `json:"reliability"`
	Machine       string     `json:"machine"`
	Used          *float64   `json:"used"`
	Limit         *float64   `json:"limit"`
	StartsAt      *time.Time `json:"starts_at"`
}

type ownerInstAccountRow struct {
	InstallationID int64           `json:"installation_id"`
	ToolAccountID  int64           `json:"tool_account_id"`
	IsDefault      bool            `json:"is_default"`
	Models         json.RawMessage `json:"models"`
	MaxSlots       *int            `json:"max_slots"`
	AvailableSlots *int            `json:"available_slots"`
	Available      *bool           `json:"available"`
	Status         string          `json:"status"`
	Warm           *bool           `json:"warm"`
	MeasuredAt     *time.Time      `json:"measured_at"`

	BindingOrigin domain.BindingOrigin `json:"binding_origin"`
}

type ownerInstallationRow struct {
	ID                 int64                 `json:"id"`
	MachineID          int64                 `json:"machine_id"`
	MachineName        string                `json:"machine_name"`
	Tool               string                `json:"tool"`
	Version            string                `json:"version"`
	ToolAccountID      *int64                `json:"tool_account_id"`
	Capabilities       json.RawMessage       `json:"capabilities"`
	LaunchConsentKind  *string               `json:"launch_consent_kind"`
	LaunchConsentState *string               `json:"launch_consent_state"`
	ParallelAccounts   *bool                 `json:"parallel_accounts"`
	MeasuredAt         *time.Time            `json:"measured_at"`
	TestedMinVersion   string                `json:"tested_min_version"`
	TestedMaxVersion   string                `json:"tested_max_version"`
	CompatStatus       string                `json:"compat_status"`
	Accounts           []ownerInstAccountRow `json:"accounts"`
}

// ownerToolAccountColumnsSQL (read through loadOwnerToolAccountDataSQL, and
// extended by loadOwnerModelSelectionDataSQL) consolidates the owner reads of:
//   - OrchestrationRepo.ListToolAccountsByOwner (tool_accounts + tool_account_choices)
//   - OrchestrationRepo.ListQuotasByOwner (quotas)
//   - OrchestrationRepo.ListInstallationsByOwner (installations + machines m.retired_at IS NULL)
//   - OrchestrationRepo.hydrateInstallationAccounts / ListInstallationAccountsByInstallationIDs (installation_accounts)
//
// Any change to filters, joins, nullability, ordering, or scanned columns in those
// functions must be applied here in lockstep (and vice versa).
const ownerToolAccountColumnsSQL = `
	COALESCE((
		SELECT json_agg(json_build_object(
			'id', ta.id,
			'owner_user_id', ta.owner_user_id,
			'provider', ta.provider,
			'label', ta.label,
			'type', ta.type,
			'billing_tier', ta.billing_tier,
			'billing_tier_override', COALESCE(ta.billing_tier_override, ''),
			'billing_tier_override_at', ta.billing_tier_override_at,
			'preferred_tool', COALESCE(ta.preferred_tool, ''),
			'prompt_cache_ttl', COALESCE(ta.prompt_cache_ttl, ''),
			'capabilities', tool_account_capabilities(ta.id, ta.capabilities),
			'key', ta.key,
			'created_at', ta.created_at,
			'manual_only', COALESCE(tac.state = 'confirmed', FALSE),
			'suspended', COALESCE(tas.state = 'confirmed', FALSE),
			'resumed', COALESCE(tas.state = 'excluded', FALSE),
			'switches_sessions_since', CASE WHEN tas.state = 'confirmed' AND tas.switches_sessions THEN tas.decided_at END,
			'zdr', CASE tazdr.state WHEN 'confirmed' THEN 'yes' WHEN 'excluded' THEN 'no' ELSE '' END,
			'supervised', COALESCE(tasup.state = 'confirmed', FALSE),
			'auto_pick_state', COALESCE(taap.state, ''),
			'access_mode', COALESCE(ta.access_mode, ''),
			'credential_custody', COALESCE(ta.credential_custody, ''),
			'credential_state', COALESCE(ta.credential_state, ''),
			'share_read', ` + accountShareReadSQL + `,
			'shareless_read', ` + accountSharelessSQL + `,
			'unused_credit', COALESCE(ta.unused_credit, ''),
			'at_zero', COALESCE(ta.at_zero, '')
		) ORDER BY ta.id ASC)
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'manual_only'
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN tool_account_choices tazdr
		       ON tazdr.tool_account_id = ta.id AND tazdr.kind = 'zdr'
		LEFT JOIN tool_account_choices tasup
		       ON tasup.tool_account_id = ta.id AND tasup.kind = 'supervised'
		LEFT JOIN tool_account_choices taap
		       ON taap.tool_account_id = ta.id AND taap.kind = 'auto_pick'
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'id', q.id,
			'tool_account_id', q.tool_account_id,
			'scope', q.scope,
			'window_name', q.window_name,
			'utilization', q.utilization,
			'resets_at', q.resets_at,
			'measured_at', q.measured_at,
			'source', q.source,
			'reliability', q.reliability,
			'machine', COALESCE(q.machine, ''),
			'used', q.used_count,
			'limit', q.limit_count,
			'starts_at', q.starts_at
		) ORDER BY q.tool_account_id ASC, q.scope ASC, q.window_name ASC)
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'id', i.id,
			'machine_id', i.machine_id,
			'machine_name', m.name,
			'tool', i.tool,
			'version', COALESCE(i.version, ''),
			'tool_account_id', ` + installationPrimaryAccountIDSQL + `,
			'capabilities', i.capabilities,
			'launch_consent_kind', i.launch_consent_kind,
			'launch_consent_state', i.launch_consent_state,
			'parallel_accounts', i.parallel_accounts,
			'measured_at', i.measured_at,
			'tested_min_version', COALESCE(i.tested_min_version, ''),
			'tested_max_version', COALESCE(i.tested_max_version, ''),
			'compat_status', i.compat_status,
			'accounts', COALESCE((
				SELECT json_agg(json_build_object(
					'installation_id', ia.installation_id,
					'tool_account_id', ia.tool_account_id,
					'is_default', ia.is_default,
					'models', ia.models,
					'max_slots', ia.max_slots,
					'available_slots', ia.available_slots,
					'available', ia.available,
					'status', COALESCE(ia.status, ''),
					'warm', ia.warm,
					'measured_at', ia.measured_at,
					'binding_origin', ia.binding_origin
				) ORDER BY ia.is_default DESC, ia.tool_account_id ASC)
				FROM installation_accounts ia
				JOIN tool_accounts ta ON ta.id = ia.tool_account_id
				WHERE ia.installation_id = i.id AND ta.ended_at IS NULL
			), '[]'::json)
		) ORDER BY m.name ASC, i.tool ASC)
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
	), '[]'::json)
`

const loadOwnerToolAccountDataSQL = `
SELECT` + ownerToolAccountColumnsSQL

// LoadOwnerToolAccountData loads an owner's tool accounts, quota windows, and
// active machine installations (including installation accounts and shared
// subscription models) in one PostgreSQL round-trip.
func (r *OrchestrationRepo) LoadOwnerToolAccountData(ctx context.Context, ownerUserID int64) (toolaccountsports.OwnerToolAccountData, error) {
	q := QuerierFromContext(ctx, r.pool)
	var accountsJSON, quotasJSON, installationsJSON []byte
	if err := q.QueryRow(ctx, loadOwnerToolAccountDataSQL, ownerUserID).Scan(
		&accountsJSON, &quotasJSON, &installationsJSON,
	); err != nil {
		return toolaccountsports.OwnerToolAccountData{}, fmt.Errorf("load tool account data for owner %d: %w", ownerUserID, err)
	}
	accounts, err := decodeOwnerToolAccounts(accountsJSON)
	if err != nil {
		return toolaccountsports.OwnerToolAccountData{}, fmt.Errorf("decode tool accounts for owner %d: %w", ownerUserID, err)
	}
	quotas, err := decodeOwnerQuotas(quotasJSON)
	if err != nil {
		return toolaccountsports.OwnerToolAccountData{}, fmt.Errorf("decode quotas for owner %d: %w", ownerUserID, err)
	}
	installations, err := decodeOwnerInstallations(installationsJSON)
	if err != nil {
		return toolaccountsports.OwnerToolAccountData{}, fmt.Errorf("decode installations for owner %d: %w", ownerUserID, err)
	}
	return toolaccountsports.OwnerToolAccountData{
		Accounts:      accounts,
		Quotas:        quotas,
		Installations: installations,
	}, nil
}

func normalizeJSONBytes(raw json.RawMessage) []byte {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	return []byte(raw)
}

func decodeOwnerToolAccounts(raw []byte) ([]domain.ToolAccount, error) {
	var rows []ownerToolAccountRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]domain.ToolAccount, 0, len(rows))
	for _, row := range rows {
		ta := domain.ToolAccount{
			ID:                    row.ID,
			OwnerUserID:           row.OwnerUserID,
			Provider:              row.Provider,
			Label:                 row.Label,
			Type:                  row.Type,
			Capabilities:          normalizeJSONBytes(row.Capabilities),
			Key:                   row.Key,
			ManualOnly:            row.ManualOnly,
			Suspended:             row.Suspended,
			Resumed:               row.Resumed,
			ZDR:                   row.ZDR,
			Supervised:            row.Supervised,
			BillingTier:           domain.NormalizeBillingTier(row.BillingTier, row.Type),
			BillingTierOverride:   domain.BillingTier(strings.ToLower(strings.TrimSpace(string(row.BillingTierOverride)))),
			BillingTierOverrideAt: utcTimePtr(row.BillingTierOverrideAt),
			PreferredTool:         row.PreferredTool,
			PromptCacheTTL:        row.PromptCacheTTL,
			CreatedAt:             row.CreatedAt.UTC(),
			AccessMode:            row.AccessMode,
			CredentialCustody:     row.CredentialCustody,
			CredentialState:       row.CredentialState,
		}
		ta.SwitchesSessionsSince = utcTimePtr(row.SwitchesSessionsSince)
		ta.AutoPick = domain.EffectiveAutoPick(row.AutoPickState)
		out = append(out, row.mark(domain.WithSubscriptionAccess(ta)))
	}
	return out, nil
}

func decodeOwnerQuotas(raw []byte) ([]domain.QuotaWindow, error) {
	var rows []ownerQuotaRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]domain.QuotaWindow, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.QuotaWindow{
			ID:            row.ID,
			ToolAccountID: row.ToolAccountID,
			Scope:         row.Scope,
			WindowName:    row.WindowName,
			Utilization:   row.Utilization,
			Used:          row.Used,
			Limit:         row.Limit,
			ResetsAt:      utcTimePtr(row.ResetsAt),
			StartsAt:      utcTimePtr(row.StartsAt),
			MeasuredAt:    row.MeasuredAt.UTC(),
			Source:        row.Source,
			Reliability:   row.Reliability,
			Machine:       row.Machine,
		})
	}
	return out, nil
}

func decodeOwnerInstallations(raw []byte) ([]domain.Installation, error) {
	var rows []ownerInstallationRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	all := make([]domain.Installation, 0, len(rows))
	for _, row := range rows {
		inst := domain.Installation{
			ID:               row.ID,
			MachineID:        row.MachineID,
			MachineName:      row.MachineName,
			Tool:             row.Tool,
			Version:          row.Version,
			ToolAccountID:    row.ToolAccountID,
			Capabilities:     normalizeJSONBytes(row.Capabilities),
			LaunchConsent:    launchConsentFromColumns(row.LaunchConsentKind, row.LaunchConsentState),
			ParallelAccounts: row.ParallelAccounts,
			MeasuredAt:       utcTimePtr(row.MeasuredAt),
			TestedMinVersion: row.TestedMinVersion,
			TestedMaxVersion: row.TestedMaxVersion,
			CompatStatus:     row.CompatStatus,
		}
		if len(row.Accounts) > 0 {
			accs := make([]domain.InstallationAccount, 0, len(row.Accounts))
			for _, ia := range row.Accounts {
				accs = append(accs, domain.InstallationAccount{
					InstallationID: ia.InstallationID,
					ToolAccountID:  ia.ToolAccountID,
					IsDefault:      ia.IsDefault,
					Models:         normalizeJSONBytes(ia.Models),
					MaxSlots:       ia.MaxSlots,
					AvailableSlots: ia.AvailableSlots,
					Available:      ia.Available,
					Status:         ia.Status,
					Warm:           ia.Warm,
					MeasuredAt:     utcTimePtr(ia.MeasuredAt),
					BindingOrigin:  ia.BindingOrigin,
				})
			}
			inst.Accounts = accs
		}
		all = append(all, inst)
	}
	return domain.ShareSubscriptionModels(all), nil
}
