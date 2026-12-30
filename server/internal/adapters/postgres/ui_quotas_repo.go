package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIQuotasRepository = (*UIRepo)(nil)

// ListUIQuotaAccounts returns the tool accounts owned by userID in provider/label/id order.
func (r *UIRepo) ListUIQuotaAccounts(ctx context.Context, userID int64) ([]uiports.UIQuotaAccountRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT ta.id, ta.provider, ta.label, ta.type, ta.billing_tier, COALESCE(ta.billing_tier_override, ''), ta.billing_tier_override_at,
		       COALESCE(ta.preferred_tool, ''), COALESCE(ta.prompt_cache_ttl, ''), ta.key, tool_account_capabilities(ta.id, ta.capabilities),
		       COALESCE(tac.state = 'confirmed', FALSE) AS manual_only,
		       COALESCE(tas.state = 'confirmed', FALSE) AS suspended,
		       COALESCE(taap.state, '') AS auto_pick_state,
		       COALESCE(tazdr.state, '') AS zdr_state,
		       COALESCE(tasup.state, '') AS supervised_state,
		       COALESCE((
		           SELECT json_agg(json_build_object(
		               'id', al.id, 'tool_account_id', al.tool_account_id, 'quota_key', al.quota_key,
		               'kind', al.kind, 'payer', al.payer, 'measure_origin', al.measure_origin,
		               'remaining_amount', al.remaining_amount, 'currency', COALESCE(al.currency, ''),
		               'expires_at', al.expires_at
		           ) ORDER BY al.quota_key ASC, al.id ASC)
		           FROM tool_account_allowances al
		           WHERE al.tool_account_id = ta.id
		       ), '[]'::json) AS allowances,
		       COALESCE((
		           SELECT json_agg(json_build_object('machine', m.name, 'kind', ic.kind, 'key', ic.key, 'state', ic.state))
		           FROM inventory_choices ic
		           JOIN machines m ON m.id = ic.machine_id
		           WHERE m.owner_user_id = ta.owner_user_id AND m.retired_at IS NULL
		             AND ic.kind IN ('tool', 'outil')
		             AND (ta.capabilities -> 'machines') ? m.name
		       ), '[]'::json) AS tool_choices
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'manual_only'
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN tool_account_choices taap
		       ON taap.tool_account_id = ta.id AND taap.kind = 'auto_pick'
		LEFT JOIN tool_account_choices tazdr
		       ON tazdr.tool_account_id = ta.id AND tazdr.kind = 'zdr'
		LEFT JOIN tool_account_choices tasup
		       ON tasup.tool_account_id = ta.id AND tasup.kind = 'supervised'
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ORDER BY ta.provider ASC, ta.label ASC, ta.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list tool accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]uiports.UIQuotaAccountRow, 0)
	for rows.Next() {
		var (
			row                        uiports.UIQuotaAccountRow
			typ, tier, tierOverrideStr string
			zdrState, supervisedState  string
			allowancesJSON             []byte
			toolChoicesJSON            []byte
		)
		if err := rows.Scan(
			&row.ID, &row.Provider, &row.Label, &typ, &tier, &tierOverrideStr, &row.BillingTierOverrideAt,
			&row.PreferredTool, &row.PromptCacheTTL, &row.Key, &row.CapabilitiesRaw, &row.ManualOnly, &row.Suspended, &row.AutoPickState,
			&zdrState, &supervisedState, &allowancesJSON, &toolChoicesJSON,
		); err != nil {
			return nil, fmt.Errorf("scan tool account: %w", err)
		}
		if row.Allowances, err = decodeAccountAllowances(allowancesJSON); err != nil {
			return nil, fmt.Errorf("tool account %d: %w", row.ID, err)
		}
		if row.ToolChoices, err = decodeAccountToolChoices(toolChoicesJSON); err != nil {
			return nil, fmt.Errorf("tool account %d: %w", row.ID, err)
		}
		applyAccountMark(&row.Marks, "zdr", zdrState)
		applyAccountMark(&row.Marks, "supervised", supervisedState)
		row.Type = domain.ToolAccountType(typ)
		row.BillingTier = domain.BillingTier(tier)
		row.BillingTierOverride = domain.BillingTier(tierOverrideStr)
		accounts = append(accounts, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool accounts: %w", err)
	}
	return accounts, nil
}

type accountAllowanceJSONRow struct {
	ID              int64      `json:"id"`
	ToolAccountID   int64      `json:"tool_account_id"`
	QuotaKey        string     `json:"quota_key"`
	Kind            string     `json:"kind"`
	Payer           string     `json:"payer"`
	MeasureOrigin   string     `json:"measure_origin"`
	RemainingAmount *float64   `json:"remaining_amount"`
	Currency        string     `json:"currency"`
	ExpiresAt       *time.Time `json:"expires_at"`
}

func decodeAccountAllowances(raw []byte) ([]domain.SubscriptionAllowance, error) {
	var parsed []accountAllowanceJSONRow
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode tool account allowances: %w", err)
	}
	var out []domain.SubscriptionAllowance
	for _, row := range parsed {
		out = append(out, domain.SubscriptionAllowance{
			ID: row.ID, ToolAccountID: row.ToolAccountID,
			QuotaKey:        domain.NormalizeAllowanceQuotaKey(row.QuotaKey),
			Kind:            domain.AllowanceKind(row.Kind),
			Payer:           domain.AllowancePayer(row.Payer),
			MeasureOrigin:   domain.AllowanceMeasureOrigin(row.MeasureOrigin),
			RemainingAmount: row.RemainingAmount, Currency: row.Currency, ExpiresAt: row.ExpiresAt,
		})
	}
	return out, nil
}

func decodeAccountToolChoices(raw []byte) (map[string][]domain.InventoryChoice, error) {
	var parsed []struct {
		Machine string `json:"machine"`
		Kind    string `json:"kind"`
		Key     string `json:"key"`
		State   string `json:"state"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode tool choices: %w", err)
	}
	out := make(map[string][]domain.InventoryChoice)
	for _, row := range parsed {
		out[row.Machine] = append(out[row.Machine], domain.InventoryChoice{Kind: row.Kind, Key: row.Key, State: row.State})
	}
	return out, nil
}

// ListUIQuotaWindows returns the quota readings of tool accounts owned by userID.
func (r *UIRepo) ListUIQuotaWindows(ctx context.Context, userID int64) ([]uiports.UIQuotaWindowRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT q.tool_account_id, q.scope, q.window_name, q.utilization,
		       q.resets_at, q.measured_at, q.source, q.reliability, q.machine,
		       q.used_count, q.limit_count
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ORDER BY q.tool_account_id ASC, q.scope ASC, q.window_name ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list quotas: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIQuotaWindowRow, 0)
	for rows.Next() {
		var row uiports.UIQuotaWindowRow
		if err := rows.Scan(
			&row.ToolAccountID, &row.Scope, &row.WindowName, &row.Utilization,
			&row.ResetsAt, &row.MeasuredAt, &row.Source, &row.Reliability, &row.Machine,
			&row.Used, &row.Limit,
		); err != nil {
			return nil, fmt.Errorf("scan quota: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quotas: %w", err)
	}
	return out, nil
}

// ListUIQuotaHistory returns up to 20000 quota history readings for userID since the given cutoff.
func (r *UIRepo) ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tool_account_id, scope, window_name, utilization, resets_at, measured_at
		FROM (
			SELECT id, tool_account_id, scope, window_name, utilization, resets_at, measured_at
			FROM quota_history
			WHERE owner_user_id = $1 AND measured_at >= $2
			ORDER BY measured_at DESC, id DESC
			LIMIT 20000
		) recent
		ORDER BY measured_at ASC, id ASC
	`, userID, since)
	if err != nil {
		return nil, fmt.Errorf("query quota history: %w", err)
	}
	defer rows.Close()

	points := make([]uiports.UIQuotaHistoryRow, 0)
	for rows.Next() {
		var row uiports.UIQuotaHistoryRow
		if err := rows.Scan(&row.ToolAccountID, &row.Scope, &row.WindowName, &row.Utilization, &row.ResetsAt, &row.MeasuredAt); err != nil {
			return nil, fmt.Errorf("scan quota history: %w", err)
		}
		points = append(points, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quota history: %w", err)
	}
	return points, nil
}

// ListUIQuotaForecastSeries returns non-flat / gap-boundary quota history readings for userID since the given cutoff.
func (r *UIRepo) ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time, staleAfter time.Duration) ([]uiports.UIQuotaSeriesRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tool_account_id, scope, window_name, utilization, resets_at, measured_at, measured_before
		FROM (
			SELECT id, tool_account_id, scope, window_name, utilization, resets_at, measured_at,
			       LAG(utilization) OVER w AS previous, LEAD(utilization) OVER w AS next,
			       LAG(measured_at) OVER w AS measured_before, LEAD(measured_at) OVER w AS measured_after
			FROM quota_history
			WHERE owner_user_id = $1 AND measured_at >= $2 AND utilization IS NOT NULL
			WINDOW w AS (PARTITION BY tool_account_id, scope, window_name ORDER BY measured_at, id)
		) h
		WHERE previous IS DISTINCT FROM utilization OR next IS DISTINCT FROM utilization
		   OR measured_at - measured_before > $3 OR measured_after - measured_at > $3
		ORDER BY measured_at, id
	`, userID, since, staleAfter)
	if err != nil {
		return nil, fmt.Errorf("query quota series: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIQuotaSeriesRow, 0)
	for rows.Next() {
		var row uiports.UIQuotaSeriesRow
		if err := rows.Scan(&row.ToolAccountID, &row.Scope, &row.WindowName, &row.Utilization, &row.ResetsAt, &row.MeasuredAt, &row.MeasuredBefore); err != nil {
			return nil, fmt.Errorf("scan quota series: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quota series: %w", err)
	}
	return out, nil
}

func (r *UIRepo) ListUIQuotaSlots(ctx context.Context, userID int64) ([]domain.InstallationAccount, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT ia.tool_account_id, ia.max_slots, ia.available_slots, ia.measured_at,
		       ia.available, COALESCE(ia.status, '')
		FROM installation_accounts ia
		JOIN installations i ON i.id = ia.installation_id
		JOIN machines m ON m.id = i.machine_id
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY ia.measured_at DESC NULLS LAST, ia.installation_id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list quota slots: %w", err)
	}
	defer rows.Close()

	var out []domain.InstallationAccount
	for rows.Next() {
		var binding domain.InstallationAccount
		if err := rows.Scan(&binding.ToolAccountID, &binding.MaxSlots, &binding.AvailableSlots, &binding.MeasuredAt,
			&binding.Available, &binding.Status); err != nil {
			return nil, fmt.Errorf("scan quota slots: %w", err)
		}
		out = append(out, binding)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quota slots: %w", err)
	}
	return out, nil
}
