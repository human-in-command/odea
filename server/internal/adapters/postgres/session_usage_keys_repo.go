package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (r *SessionRepo) ListOwnerKeyUsage(ctx context.Context, ownerUserID int64, accountIDs []int64, since, until time.Time) (sessions []domain.UsageScreenSessionInput, usedIDs map[int64]bool, err error) {
	usedIDs = make(map[int64]bool)
	querier := QuerierFromContext(ctx, r.pool)
	used, err := querier.Query(ctx, `
		SELECT ta.id
		FROM tool_accounts ta
		WHERE ta.owner_user_id = $1 AND ta.id = ANY($2::bigint[])
		  AND EXISTS (
		      SELECT 1
		      FROM sessions s
		      JOIN agents a ON a.id = s.agent_id
		      JOIN machines m ON m.id = a.machine_id
		      JOIN `+keyUsageRowsSQL+` am ON am.session_id = s.id
		      WHERE s.tool_account_id = ta.id AND m.owner_user_id = $1 AND a.agent_type <> 'human'
		        AND (am.input_tokens + am.output_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0) > 0
		             OR COALESCE(am.requests, 0) > 0))
	`, ownerUserID, accountIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("list used key accounts: %w", err)
	}
	defer used.Close()
	for used.Next() {
		var accountID int64
		if err := used.Scan(&accountID); err != nil {
			return nil, nil, fmt.Errorf("scan used key account: %w", err)
		}
		usedIDs[accountID] = true
	}
	if err := used.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate used key accounts: %w", err)
	}

	rows, err := querier.Query(ctx, `
		SELECT s.id, s.tool_account_id, COALESCE(NULLIF(a.agent_type, ''), s.adapter, ''),
		       COALESCE(ta.provider, ''), COALESCE(NULLIF(s.adapter, ''), a.agent_type), s.model,
		       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')),
		       am.minute, am.input_tokens, am.output_tokens, am.cache_read_tokens,
		       COALESCE(am.cache_write_tokens, 0),
		       CASE WHEN sm.tokens_at IS NOT NULL THEN (sm.tokens_cache_write IS NOT NULL) ELSE (am.cache_write_tokens IS NOT NULL) END,
		       COALESCE(am.requests, 0),
		       CASE WHEN sm.tokens_at IS NOT NULL THEN (sm.tokens_request_count IS NOT NULL) ELSE (am.requests IS NOT NULL) END,
		       am.cache_write_5m_tokens, am.cache_write_1h_tokens, am.prompt_tokens, am.prompt_tokens_per_call
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		JOIN `+keyUsageRowsSQL+` am ON am.session_id = s.id
		WHERE m.owner_user_id = $1 AND a.agent_type <> 'human' AND s.tool_account_id = ANY($2::bigint[])
		  AND am.minute >= $3 AND am.minute < $4
		  AND (am.input_tokens + am.output_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0) > 0
		       OR COALESCE(am.requests, 0) > 0)
		ORDER BY s.id, am.minute
	`, ownerUserID, accountIDs, since, until)
	if err != nil {
		return nil, nil, fmt.Errorf("list key usage minutes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			session                  domain.UsageScreenSessionInput
			accountProvider, adapter string
			tier                     domain.BillingTier
			minute                   domain.UsageCostMinute
		)
		if err := rows.Scan(
			&session.ID, &session.ToolAccountID, &session.Tool, &accountProvider, &adapter, &session.Model, &tier,
			&minute.Minute, &minute.Input, &minute.Output, &minute.CacheRead,
			&minute.CacheWrite, &minute.CacheWriteReported, &minute.Requests, &minute.RequestsReported,
			&minute.CacheWrite5m, &minute.CacheWrite1h, &minute.PromptTokens, &minute.PromptTokensPerCall,
		); err != nil {
			return nil, nil, fmt.Errorf("scan key usage minute: %w", err)
		}
		if len(sessions) == 0 || sessions[len(sessions)-1].ID != session.ID {
			session.Provider = domain.ResolveUsageSessionProvider(accountProvider, session.Tool, adapter)
			session.BillingTier = &tier
			sessions = append(sessions, session)
		}
		last := &sessions[len(sessions)-1]
		last.CostMinutes = append(last.CostMinutes, minute)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate key usage minutes: %w", err)
	}
	return sessions, usedIDs, nil
}
