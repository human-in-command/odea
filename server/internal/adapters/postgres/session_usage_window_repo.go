package postgres

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

var _ sessionports.SessionUsageBatchRepository = (*SessionRepo)(nil)

// LoadUsageWindowBundle reads usage sessions, minute-bucketed samples, and
// (when includeCacheMinutes is true) cache-efficiency minutes in a single scan
// of activity_minutes.
func (r *SessionRepo) LoadUsageWindowBundle(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
	stepSeconds float64,
	maxBar int64,
	includeCacheMinutes bool,
) (sessionports.UsageWindowBundle, error) {
	bundle := sessionports.UsageWindowBundle{
		Samples:      make(map[int64][]domain.UsageMinuteSample),
		CacheMinutes: make(map[int64][]domain.UsageCacheMinute),
		CostMinutes:  make(map[int64][]domain.UsageCostMinute),
	}
	q := QuerierFromContext(ctx, r.pool)
	cacheSince := since
	if includeCacheMinutes {
		cacheSince = since.Add(-domain.CacheColdReloadLookback)
	}
	rows, err := q.Query(ctx, usageWindowBundleQuery(), ownerUserID, since, until, cacheSince, stepSeconds, maxBar, includeCacheMinutes)
	if err != nil {
		return bundle, fmt.Errorf("load usage window bundle: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := scanUsageWindowBundleRow(rows, &bundle); err != nil {
			return bundle, err
		}
	}
	if err := rows.Err(); err != nil {
		return bundle, fmt.Errorf("iterate usage window bundle: %w", err)
	}
	sortUsageWindowBundle(&bundle)
	return bundle, nil
}

func scanUsageWindowBundleRow(rows pgx.Rows, bundle *sessionports.UsageWindowBundle) error {
	var (
		rowKind, code, role, agent, agType, machine, repo, adapter, accProv, accLabel, tier string
		spawnType, spawnReqHandle, repoRemote, repoRoot, cwd, agentRepo                     string
		sid, inTok, outTok, crTok, cwTok, reqTotal, machID                                  int64
		cwReported, reqReported                                                             bool
		toolAccID, spawnActionID, spawnThreadID, repoID, bar                                *int64
		cw5m, cw1h, promptTok, promptPerCall                                                *int64
		model, reasoning, ctxNature, sampleReasoning                                        *string
		startedAt, endedAt, cacheMinute                                                     *time.Time
		ctxUsed, ctxMax                                                                     *int
		spawnParams                                                                         []byte
	)
	if err := rows.Scan(
		&rowKind, &sid, &code, &role, &agent, &agType, &machine, &repo, &adapter,
		&toolAccID, &accProv, &accLabel, &tier, &model, &reasoning, &startedAt, &endedAt,
		&ctxUsed, &ctxMax, &ctxNature,
		&inTok, &outTok, &crTok, &cwTok, &cwReported, &reqTotal, &reqReported,
		&spawnActionID, &spawnType, &spawnReqHandle, &spawnThreadID, &spawnParams,
		&repoID, &repoRemote, &repoRoot, &cwd, &machID, &agentRepo,
		&bar, &sampleReasoning, &cacheMinute, &cw5m, &cw1h, &promptTok, &promptPerCall,
	); err != nil {
		return fmt.Errorf("scan usage window bundle row: %w", err)
	}
	switch rowKind {
	case "session":
		row := sessionports.UsageSessionRow{
			ID: sid, Code: code, Role: role, Agent: agent, AgentType: agType, Machine: machine,
			Repo: repo, Adapter: adapter, ToolAccountID: toolAccID, AccountProvider: accProv,
			AccountLabel: accLabel, BillingTier: domain.BillingTier(tier), Model: model,
			Reasoning: reasoning, EndedAt: endedAt, ContextUsed: ctxUsed, ContextMax: ctxMax,
			ContextNature: ctxNature, InTok: inTok, OutTok: outTok, CRTok: crTok, CWTok: cwTok,
			CacheWriteReported: cwReported, Requests: reqTotal, RequestsReported: reqReported,
			SpawnActionID: spawnActionID, SpawnActionType: spawnType,
			SpawnRequesterHandle: spawnReqHandle, SpawnOriginThreadID: spawnThreadID,
			SpawnParameters: spawnParams, RepositoryID: repoID, RepoRemote: repoRemote,
			RepoRoot: repoRoot, CWD: cwd, MachineID: machID, AgentRepo: agentRepo,
		}
		if startedAt != nil {
			row.StartedAt = *startedAt
		}
		bundle.Sessions = append(bundle.Sessions, row)
	case "sample":
		if bar == nil || sampleReasoning == nil {
			return nil
		}
		bundle.Samples[sid] = append(bundle.Samples[sid], domain.UsageMinuteSample{
			Bar: *bar, Reasoning: *sampleReasoning, Input: inTok, Output: outTok,
			CacheRead: crTok, CacheWrite: cwTok, CacheWriteReported: cwReported,
			Requests: reqTotal, RequestsReported: reqReported,
		})
	case "cache":
		if cacheMinute == nil {
			return nil
		}
		bundle.CacheMinutes[sid] = append(bundle.CacheMinutes[sid], domain.UsageCacheMinute{
			Minute: *cacheMinute, Input: inTok, CacheRead: crTok, CacheWrite: cwTok,
		})
	case "cost":
		if cacheMinute == nil || bar == nil {
			return nil
		}
		bundle.CostMinutes[sid] = append(bundle.CostMinutes[sid], domain.UsageCostMinute{
			Minute: *cacheMinute, Bar: *bar,
			Input: inTok, Output: outTok, CacheRead: crTok,
			CacheWrite: cwTok, CacheWriteReported: cwReported,
			CacheWrite5m: cw5m, CacheWrite1h: cw1h,
			Requests: reqTotal, RequestsReported: reqReported,
			PromptTokens: promptTok, PromptTokensPerCall: promptPerCall,
		})
	}
	return nil
}

func sortUsageWindowBundle(bundle *sessionports.UsageWindowBundle) {
	sort.Slice(bundle.Sessions, func(i, j int) bool {
		return bundle.Sessions[i].ID < bundle.Sessions[j].ID
	})
	for sid, list := range bundle.Samples {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Bar != list[j].Bar {
				return list[i].Bar < list[j].Bar
			}
			return list[i].Reasoning < list[j].Reasoning
		})
		bundle.Samples[sid] = list
	}
	for sid, list := range bundle.CacheMinutes {
		sort.Slice(list, func(i, j int) bool {
			return list[i].Minute.Before(list[j].Minute)
		})
		bundle.CacheMinutes[sid] = list
	}
	for sid, list := range bundle.CostMinutes {
		sort.Slice(list, func(i, j int) bool {
			return list[i].Minute.Before(list[j].Minute)
		})
		bundle.CostMinutes[sid] = list
	}
}

func usageWindowBundleQuery() string {
	return usageWindowBundleCTEs() + `
		SELECT 'session'::text,
		       acts.id, acts.code, acts.role, acts.agent_name, acts.agent_type, acts.machine_name, acts.repo, acts.adapter,
		       acts.tool_account_id, acts.account_provider, acts.account_label, acts.billing_tier,
		       acts.model, acts.reasoning, acts.started_at, acts.ended_at,
		       acts.context_used, acts.context_max, acts.nature,
		       acts.in_tok, acts.out_tok, acts.cr_tok, acts.cw_tok, acts.cw_reported, acts.req_total, acts.req_reported,
		       acts.spawn_action_id,
		       COALESCE(sa.type, ''),
		       COALESCE(sa.requester_handle, ''),
		       sa.origin_thread_id,
		       CASE WHEN sa.parameters IS NOT NULL
		            THEN jsonb_strip_nulls(jsonb_build_object('level', sa.parameters->'` + apiv3.ParamLevel + `', 'rank', sa.parameters->'` + apiv3.ParamRank + `'))
		            ELSE NULL
		       END,
		       acts.repository_id, acts.repo_remote, acts.repo_root, acts.cwd, acts.machine_id, acts.agent_repo,
		       NULL::bigint, NULL::text, NULL::timestamptz, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint
		FROM active_sessions acts
		LEFT JOIN actions sa ON sa.id = acts.spawn_action_id
		UNION ALL
		SELECT 'sample'::text,
		       am.session_id, '', '', '', '', '', '', '',
		       NULL::bigint, '', '', '',
		       NULL::text, NULL::text, NULL::timestamptz, NULL::timestamptz,
		       NULL::int, NULL::int, NULL::text,
		       SUM(am.input_tokens)::bigint, SUM(am.output_tokens)::bigint,
		       SUM(am.cache_read_tokens)::bigint, COALESCE(SUM(am.cache_write_tokens), 0)::bigint,
		       (COUNT(am.cache_write_tokens) > 0),
		       COALESCE(SUM(am.requests), 0)::bigint,
		       (COUNT(am.requests) > 0),
		       NULL::bigint, '', '', NULL::bigint, NULL::jsonb,
		       NULL::bigint, '', '', '', 0::bigint, '',
		       LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM am.minute - $2) / $5)::bigint, 0), $6),
		       COALESCE(am.reasoning, ''),
		       NULL::timestamptz, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint
		FROM am_range am
		JOIN active_sessions acts ON acts.id = am.session_id
		WHERE am.minute >= $2
		GROUP BY am.session_id,
		         LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM am.minute - $2) / $5)::bigint, 0), $6),
		         COALESCE(am.reasoning, '')
		HAVING SUM(am.input_tokens + am.output_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0)) > 0
		    OR COALESCE(SUM(am.requests), 0) > 0
		UNION ALL
		SELECT 'cache'::text,
		       am.session_id, '', '', '', '', '', '', '',
		       NULL::bigint, '', '', '',
		       NULL::text, NULL::text, NULL::timestamptz, NULL::timestamptz,
		       NULL::int, NULL::int, NULL::text,
		       am.input_tokens::bigint, 0::bigint, am.cache_read_tokens::bigint,
		       COALESCE(am.cache_write_tokens, 0)::bigint,
		       FALSE, 0::bigint, FALSE,
		       NULL::bigint, '', '', NULL::bigint, NULL::jsonb,
		       NULL::bigint, '', '', '', 0::bigint, '',
		       NULL::bigint, NULL::text, am.minute, NULL::bigint, NULL::bigint, NULL::bigint, NULL::bigint
		FROM am_range am
		JOIN active_sessions acts ON acts.id = am.session_id
		WHERE $7::bool
		  AND (am.input_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0)) > 0
		UNION ALL
		SELECT 'cost'::text,
		       am.session_id, '', '', '', '', '', '', '',
		       NULL::bigint, '', '', '',
		       NULL::text, NULL::text, NULL::timestamptz, NULL::timestamptz,
		       NULL::int, NULL::int, NULL::text,
		       am.input_tokens::bigint, am.output_tokens::bigint,
		       am.cache_read_tokens::bigint, COALESCE(am.cache_write_tokens, 0)::bigint,
		       (am.cache_write_tokens IS NOT NULL),
		       COALESCE(am.requests, 0)::bigint, (am.requests IS NOT NULL),
		       NULL::bigint, '', '', NULL::bigint, NULL::jsonb,
		       NULL::bigint, '', '', '', 0::bigint, '',
		       LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM am.minute - $2) / $5)::bigint, 0), $6),
		       NULL::text, am.minute,
		       am.cache_write_5m_tokens, am.cache_write_1h_tokens, am.prompt_tokens, am.prompt_tokens_per_call
		FROM am_range am
		JOIN active_sessions acts ON acts.id = am.session_id
		WHERE am.minute >= $2
		  AND ((am.input_tokens + am.output_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0)) > 0
		       OR COALESCE(am.requests, 0) > 0)
	`
}

func usageWindowBundleCTEs() string {
	return `
		WITH owner_sessions AS (
			SELECT s.id, COALESCE(s.code, '') AS code, COALESCE(s.role, '') AS role,
			       a.name AS agent_name, a.agent_type, m.name AS machine_name,
			       COALESCE(NULLIF(a.repo, ''), '?') AS repo,
			       COALESCE(NULLIF(s.adapter, ''), a.agent_type) AS adapter,
			       s.tool_account_id,
			       COALESCE(ta.provider, '') AS account_provider,
			       COALESCE(ta.label, '') AS account_label,
			       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')) AS billing_tier,
			       s.model, s.reasoning, s.started_at, s.ended_at,
			       sm.context_used, sm.context_max, sm.nature,
			       sm.tokens_at, sm.tokens_cache_write, sm.tokens_request_count,
			       s.spawn_action_id,
			       s.repository_id, COALESCE(s.repo_remote, '') AS repo_remote,
			       COALESCE(s.repo_root, '') AS repo_root, COALESCE(s.cwd, '') AS cwd,
			       a.machine_id, COALESCE(a.repo, '') AS agent_repo
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
			LEFT JOIN session_metrics sm ON sm.session_id = s.id
			WHERE m.owner_user_id = $1
			  AND a.agent_type <> 'human'
		),
		am_range AS MATERIALIZED (
			SELECT am.session_id, am.minute, am.reasoning,
			       am.input_tokens, am.output_tokens, am.cache_read_tokens,
			       am.cache_write_tokens, am.cache_write_5m_tokens, am.cache_write_1h_tokens,
			       am.prompt_tokens, am.prompt_tokens_per_call, am.requests
			FROM activity_minutes am
			JOIN owner_sessions os ON os.id = am.session_id
			WHERE am.minute >= $4 AND am.minute < $3
		),
		active_sessions AS MATERIALIZED (
			SELECT os.id, os.code, os.role, os.agent_name, os.agent_type, os.machine_name,
			       os.repo, os.adapter, os.tool_account_id, os.account_provider, os.account_label,
			       os.billing_tier, os.model, os.reasoning, os.started_at, os.ended_at,
			       os.context_used, os.context_max, os.nature,
			       COALESCE(agg.in_tok, 0)::bigint AS in_tok,
			       COALESCE(agg.out_tok, 0)::bigint AS out_tok,
			       COALESCE(agg.cr_tok, 0)::bigint AS cr_tok,
			       COALESCE(agg.cw_tok, 0)::bigint AS cw_tok,
			       CASE WHEN os.tokens_at IS NOT NULL THEN (os.tokens_cache_write IS NOT NULL)
			            ELSE (COALESCE(agg.cw_count, 0) > 0) END AS cw_reported,
			       COALESCE(agg.req_total, 0)::bigint AS req_total,
			       CASE WHEN os.tokens_at IS NOT NULL THEN (os.tokens_request_count IS NOT NULL)
			            ELSE (COALESCE(agg.req_count, 0) > 0) END AS req_reported,
			       os.spawn_action_id,
			       os.repository_id, os.repo_remote, os.repo_root, os.cwd, os.machine_id, os.agent_repo
			FROM owner_sessions os
			LEFT JOIN (
				SELECT am.session_id,
				       SUM(am.input_tokens) AS in_tok, SUM(am.output_tokens) AS out_tok,
				       SUM(am.cache_read_tokens) AS cr_tok, SUM(am.cache_write_tokens) AS cw_tok,
				       COUNT(am.cache_write_tokens) AS cw_count,
				       SUM(am.requests) AS req_total, COUNT(am.requests) AS req_count
				FROM am_range am
				WHERE am.minute >= $2
				GROUP BY am.session_id
			) agg ON agg.session_id = os.id
			WHERE (os.ended_at IS NULL AND os.started_at < $3) OR agg.session_id IS NOT NULL
		)
	`
}

// LoadOwnerUsageAccountsAndSummary reads the owner's tool accounts (with last
// activity timestamp and 7d working seconds) and 24h/7d usage summary in one
// consolidated query.
func (r *SessionRepo) LoadOwnerUsageAccountsAndSummary(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
) (sessionports.OwnerUsageAccountsAndSummary, error) {
	res := sessionports.OwnerUsageAccountsAndSummary{
		Accounts: make([]sessionports.UsageAccountRow, 0),
		Summary: sessionports.OwnerAccountUsageSummary{
			ByAccount:  make(map[int64]sessionports.AccountUsageSummary),
			ByProvider: make(map[string]sessionports.AccountUsageSummary),
		},
	}
	nowUTC := now.UTC()
	since7d := nowUTC.Add(-7 * 24 * time.Hour)
	since24h := nowUTC.Add(-24 * time.Hour)

	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, ownerUsageAccountsAndSummaryQuery(), ownerUserID, since7d, since24h, nowUTC)
	if err != nil {
		return res, fmt.Errorf("load owner usage accounts and summary: %w", err)
	}
	defer rows.Close()

	acc := newAccountUsageAccumulator()
	workingSec7d := make(map[int64]int64)
	for rows.Next() {
		if err := scanOwnerUsageAccountOrSummaryRow(rows, &res, acc, workingSec7d); err != nil {
			return res, err
		}
	}
	if err := rows.Err(); err != nil {
		return res, fmt.Errorf("iterate owner usage accounts and summary: %w", err)
	}
	acc.finalize(&res.Summary)
	for i := range res.Accounts {
		res.Accounts[i].ActiveSeconds7d = workingSec7d[res.Accounts[i].ID]
	}
	sort.Slice(res.Accounts, func(i, j int) bool {
		return res.Accounts[i].ID < res.Accounts[j].ID
	})
	return res, nil
}

func scanOwnerUsageAccountOrSummaryRow(
	rows pgx.Rows,
	res *sessionports.OwnerUsageAccountsAndSummary,
	acc *accountUsageAccumulator,
	workingSec7d map[int64]int64,
) error {
	var (
		rowKind, accRowProv, label, accType, tier, tierOverride string
		taID, workSec                                           int64
		lastActAt                                               *time.Time
		sRow                                                    accountUsageRow
	)
	if err := rows.Scan(
		&rowKind, &taID, &accRowProv, &label, &accType, &tier, &tierOverride, &lastActAt,
		&sRow.accID, &sRow.accProv, &sRow.model, &sRow.agType, &sRow.adapter,
		&sRow.dayIdx, &sRow.is24h, &sRow.sid,
		&sRow.inTok, &sRow.outTok, &sRow.crTok, &sRow.cwTok, &sRow.cwReported, &sRow.reqs, &sRow.reqReported,
		&workSec,
	); err != nil {
		return fmt.Errorf("scan owner usage account or summary: %w", err)
	}
	if rowKind == "account" {
		if lastActAt != nil {
			t := lastActAt.UTC()
			lastActAt = &t
		}
		res.Accounts = append(res.Accounts, sessionports.UsageAccountRow{
			ID: taID, Provider: accRowProv, Label: label, Type: accType,
			BillingTier: tier, BillingTierOverride: tierOverride, LastActivityAt: lastActAt,
		})
		return nil
	}
	acc.add(&res.Summary, sRow)
	if sRow.accID != nil && *sRow.accID > 0 {
		workingSec7d[*sRow.accID] += workSec
	}
	return nil
}

func ownerUsageAccountsAndSummaryQuery() string {
	return `
		SELECT 'account'::text,
		       ta.id, ta.provider, ta.label, ta.type,
		       COALESCE(ta.billing_tier, ''), COALESCE(ta.billing_tier_override, ''),
		       (SELECT MAX(last_am.minute)
		          FROM sessions s
		          CROSS JOIN LATERAL (
		              SELECT am.minute
		              FROM activity_minutes am
		              WHERE am.session_id = s.id
		              ORDER BY am.minute DESC
		              LIMIT 1
		          ) last_am
		         WHERE s.tool_account_id = ta.id),
		       NULL::bigint, ''::text, ''::text, ''::text, ''::text, 0::int, FALSE, 0::bigint,
		       0::bigint, 0::bigint, 0::bigint, 0::bigint, FALSE, 0::bigint, FALSE, 0::bigint
		FROM tool_accounts ta
		WHERE ta.owner_user_id = $1
		UNION ALL
		SELECT 'summary'::text,
		       0::bigint, ''::text, ''::text, ''::text, ''::text, ''::text, NULL::timestamptz,
		       s.tool_account_id,
		       COALESCE(ta.provider, ''),
		       COALESCE(s.model, ''),
		       a.agent_type,
		       COALESCE(NULLIF(s.adapter, ''), a.agent_type),
		       LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM am.minute - $2) / 86400.0)::int, 0), 6) AS day_idx,
		       am.minute >= $3 AS is_24h,
		       s.id,
		       SUM(am.input_tokens)::bigint,
		       SUM(am.output_tokens)::bigint,
		       SUM(am.cache_read_tokens)::bigint,
		       COALESCE(SUM(am.cache_write_tokens), 0)::bigint,
		       (COUNT(am.cache_write_tokens) > 0),
		       COALESCE(SUM(am.requests), 0)::bigint,
		       (COUNT(am.requests) > 0),
		       COALESCE(SUM(am.working_seconds), 0)::bigint
		FROM activity_minutes am
		JOIN sessions s ON s.id = am.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		WHERE m.owner_user_id = $1
		  AND a.agent_type <> 'human'
		  AND am.minute >= $2
		  AND am.minute <= $4
		GROUP BY s.tool_account_id, ta.provider, s.model, a.agent_type, s.adapter, day_idx, is_24h, s.id
	`
}
