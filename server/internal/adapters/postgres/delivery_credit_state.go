package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// loadExhaustedQuotasAndPausedAccounts reads exhausted quota windows and
// capability-bearing tool accounts for ownerIDs in one query.
func loadExhaustedQuotasAndPausedAccounts(
	ctx context.Context,
	q Querier,
	ownerIDs []int64,
	now time.Time,
) (map[int64]map[string][]domain.QuotaWindow, error) {
	rows, err := q.Query(ctx, `
		SELECT 'quota'::text,
		       ta.owner_user_id,
		       ta.id,
		       lower(ta.provider),
		       ''::text,
		       ''::text,
		       ''::text,
		       NULL::jsonb,
		       q.scope,
		       q.window_name,
		       q.utilization,
		       q.resets_at,
		       q.measured_at
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.owner_user_id = ANY($1::bigint[])
		  AND q.utilization IS NOT NULL
		  AND q.utilization >= $2
		  AND q.measured_at >= $3
		  AND (q.resets_at IS NULL OR q.resets_at > $4)
		UNION ALL
		SELECT 'account'::text,
		       ta.owner_user_id,
		       ta.id,
		       lower(ta.provider),
		       ta.type,
		       ta.billing_tier,
		       COALESCE(ta.billing_tier_override, ''),
		       ta.capabilities,
		       ''::text,
		       ''::text,
		       NULL::double precision,
		       NULL::timestamptz,
		       NULL::timestamptz
		FROM tool_accounts ta
		WHERE ta.owner_user_id = ANY($1::bigint[])
		  AND ta.capabilities IS NOT NULL
	`, ownerIDs, domain.WallThreshold, now.Add(-domain.CreditMeasureMaxAge), now)
	if err != nil {
		return nil, fmt.Errorf("load exhausted quotas and paused accounts: %w", err)
	}
	defer rows.Close()

	exhaustedByOwnerProv := make(map[int64]map[string][]domain.QuotaWindow)
	accountsByOwner := make(map[int64][]domain.ToolAccount)
	for rows.Next() {
		var (
			kind, prov, accType, tier, tierOverride, scope, winName string
			ownerID, accID                                          int64
			caps                                                    []byte
			util                                                    *float64
			resetsAt, measuredAt                                    *time.Time
		)
		if err := rows.Scan(
			&kind, &ownerID, &accID, &prov, &accType, &tier, &tierOverride,
			&caps, &scope, &winName, &util, &resetsAt, &measuredAt,
		); err != nil {
			return nil, fmt.Errorf("scan exhausted quota or paused account: %w", err)
		}
		if kind == "account" {
			accountsByOwner[ownerID] = append(accountsByOwner[ownerID], domain.ToolAccount{
				ID:                  accID,
				OwnerUserID:         ownerID,
				Provider:            prov,
				Type:                accType,
				BillingTier:         domain.BillingTier(tier),
				BillingTierOverride: domain.BillingTier(tierOverride),
				Capabilities:        caps,
			})
			continue
		}
		var w domain.QuotaWindow
		w.Scope = scope
		w.WindowName = winName
		w.Utilization = util
		w.ResetsAt = resetsAt
		if measuredAt != nil {
			w.MeasuredAt = *measuredAt
		}
		if exhaustedByOwnerProv[ownerID] == nil {
			exhaustedByOwnerProv[ownerID] = make(map[string][]domain.QuotaWindow)
		}
		exhaustedByOwnerProv[ownerID][prov] = append(exhaustedByOwnerProv[ownerID][prov], w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate exhausted quotas and paused accounts: %w", err)
	}
	for ownerID, accounts := range accountsByOwner {
		addPausedAccounts(exhaustedByOwnerProv, ownerID, accounts, now)
	}
	return exhaustedByOwnerProv, nil
}

// GetOwnerCreditAndSuspensionStates computes Suspended, CreditPaused, and
// CreditPausedUntil for an owner's sessions from one consolidated query over
// quotas, paused accounts, and switching suspensions, reusing the installations
// provider map already read by the caller.
func (r *OrchestrationRepo) GetOwnerCreditAndSuspensionStates(
	ctx context.Context,
	ownerUserID int64,
	sessions []orchestrationports.DeliverySessionCreditInput,
	instProvByMachineTool map[int64]map[string]string,
) (map[int64]domain.DeliverySessionState, error) {
	out := make(map[int64]domain.DeliverySessionState, len(sessions))
	if ownerUserID <= 0 || len(sessions) == 0 {
		return out, nil
	}
	now := r.nowUTC()
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, ownerCreditAndSuspensionQuery(), ownerUserID, domain.WallThreshold, now.Add(-domain.CreditMeasureMaxAge), now)
	if err != nil {
		return nil, fmt.Errorf("load owner credit and suspension states: %w", err)
	}
	defer rows.Close()

	exhaustedByOwnerProv := make(map[int64]map[string][]domain.QuotaWindow)
	var accounts []domain.ToolAccount
	var suspended []string
	for rows.Next() {
		var (
			kind, prov, accType, tier, tierOverride, scope, winName string
			accID                                                   int64
			caps                                                    []byte
			util                                                    *float64
			resetsAt, measuredAt                                    *time.Time
		)
		if err := rows.Scan(
			&kind, &accID, &prov, &accType, &tier, &tierOverride, &caps,
			&scope, &winName, &util, &resetsAt, &measuredAt,
		); err != nil {
			return nil, fmt.Errorf("scan owner credit and suspension state: %w", err)
		}
		switch kind {
		case "suspended":
			suspended = append(suspended, prov)
		case "account":
			accounts = append(accounts, domain.ToolAccount{
				ID: accID, OwnerUserID: ownerUserID, Provider: prov,
				Type: accType, BillingTier: domain.BillingTier(tier), BillingTierOverride: domain.BillingTier(tierOverride), Capabilities: caps,
			})
		case "quota":
			var w domain.QuotaWindow
			w.Scope, w.WindowName, w.Utilization, w.ResetsAt = scope, winName, util, resetsAt
			if measuredAt != nil {
				w.MeasuredAt = *measuredAt
			}
			if exhaustedByOwnerProv[ownerUserID] == nil {
				exhaustedByOwnerProv[ownerUserID] = make(map[string][]domain.QuotaWindow)
			}
			exhaustedByOwnerProv[ownerUserID][prov] = append(exhaustedByOwnerProv[ownerUserID][prov], w)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner credit and suspension states: %w", err)
	}
	if len(accounts) > 0 {
		addPausedAccounts(exhaustedByOwnerProv, ownerUserID, accounts, now)
	}

	states := make([]domain.DeliverySessionState, len(sessions))
	metas := make([]deliverySessionMeta, len(sessions))
	for i, s := range sessions {
		states[i] = domain.DeliverySessionState{
			SessionID:   s.SessionID,
			MachineID:   s.MachineID,
			OwnerUserID: ownerUserID,
			Suspended:   deliverySuspended(s.Adapter, s.AgentType, suspended),
		}
		metas[i] = deliverySessionMeta{
			state:          &states[i],
			adapter:        s.Adapter,
			agentType:      s.AgentType,
			model:          s.Model,
			linkedProvider: s.LinkedProvider,
		}
	}
	if len(exhaustedByOwnerProv[ownerUserID]) > 0 {
		markCreditPausedSessions(metas, exhaustedByOwnerProv, instProvByMachineTool, now)
	}
	for _, st := range states {
		out[st.SessionID] = st
	}
	return out, nil
}

func ownerCreditAndSuspensionQuery() string {
	return `
		SELECT 'quota'::text,
		       ta.id,
		       lower(ta.provider),
		       ''::text, ''::text, ''::text, NULL::jsonb,
		       q.scope, q.window_name, q.utilization, q.resets_at, q.measured_at
		FROM quotas q
		JOIN tool_accounts ta ON ta.id = q.tool_account_id
		WHERE ta.owner_user_id = $1
		  AND q.utilization IS NOT NULL
		  AND q.utilization >= $2
		  AND q.measured_at >= $3
		  AND (q.resets_at IS NULL OR q.resets_at > $4)
		UNION ALL
		SELECT 'account'::text,
		       ta.id,
		       lower(ta.provider),
		       ta.type, ta.billing_tier, COALESCE(ta.billing_tier_override, ''), ta.capabilities,
		       ''::text, ''::text, NULL::double precision, NULL::timestamptz, NULL::timestamptz
		FROM tool_accounts ta
		WHERE ta.owner_user_id = $1
		  AND ta.capabilities IS NOT NULL
		UNION ALL
		SELECT 'suspended'::text,
		       0::bigint,
		       lower(ta.provider),
		       ''::text, ''::text, ''::text, NULL::jsonb,
		       ''::text, ''::text, NULL::double precision, NULL::timestamptz, NULL::timestamptz
		FROM tool_account_choices tac
		JOIN tool_accounts ta ON ta.id = tac.tool_account_id
		WHERE ta.owner_user_id = $1
		  AND tac.kind = 'suspended'
		  AND tac.state = 'confirmed'
		GROUP BY lower(ta.provider)
		HAVING bool_and(tac.switches_sessions)
	`
}
