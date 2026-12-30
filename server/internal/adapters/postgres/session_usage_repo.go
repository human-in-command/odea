package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionUsageRepository = (*SessionRepo)(nil)
var _ sessionports.SessionLaunchUsageRepository = (*SessionRepo)(nil)
var _ sessionports.AccountUsageRepository = (*SessionRepo)(nil)
var _ sessionports.SessionUsageLegacyRepository = (*SessionRepo)(nil)

// ListOwnerRepoColors returns the repository color slot assignments for ownerUserID.
func (r *SessionRepo) ListOwnerRepoColors(ctx context.Context, ownerUserID int64) (map[string]int, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT repo, slot FROM repo_colors WHERE owner_user_id = $1
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list owner repo colors: %w", err)
	}
	defer rows.Close()

	out := make(map[string]int)
	for rows.Next() {
		var rName string
		var slot int
		if err := rows.Scan(&rName, &slot); err != nil {
			return nil, fmt.Errorf("scan owner repo color: %w", err)
		}
		out[rName] = slot
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner repo colors: %w", err)
	}
	return out, nil
}

// ListUsageSessions returns non-human sessions owned by ownerUserID that are
// either still open before until or have activity minutes in [since, until).
func (r *SessionRepo) ListUsageSessions(ctx context.Context, ownerUserID int64, since, until time.Time) ([]sessionports.UsageSessionRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''), a.name, a.agent_type, m.name,
		       COALESCE(NULLIF(a.repo, ''), '?'),
		       COALESCE(NULLIF(s.adapter, ''), a.agent_type),
		       s.tool_account_id,
		       COALESCE(ta.provider, ''),
		       COALESCE(ta.label, ''),
		       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')),
		       s.model, s.reasoning, s.started_at, s.ended_at,
		       sm.context_used, sm.context_max, sm.nature,
		       COALESCE(SUM(am.input_tokens), 0),
		       COALESCE(SUM(am.output_tokens), 0),
		       COALESCE(SUM(am.cache_read_tokens), 0),
		       COALESCE(SUM(am.cache_write_tokens), 0),
		       CASE WHEN sm.tokens_at IS NOT NULL THEN (sm.tokens_cache_write IS NOT NULL) ELSE (COUNT(am.cache_write_tokens) > 0) END,
		       COALESCE(SUM(am.requests), 0),
		       CASE WHEN sm.tokens_at IS NOT NULL THEN (sm.tokens_request_count IS NOT NULL) ELSE (COUNT(am.requests) > 0) END
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		LEFT JOIN activity_minutes am ON am.session_id = s.id AND am.minute >= $2 AND am.minute < $3
		WHERE m.owner_user_id = $1
		  AND a.agent_type <> 'human'
		  AND ((s.ended_at IS NULL AND s.started_at < $3) OR am.session_id IS NOT NULL)
		GROUP BY s.id, a.id, m.id, ta.id, sm.context_used, sm.context_max, sm.nature, sm.tokens_at, sm.tokens_cache_write, sm.tokens_request_count
	`, ownerUserID, since, until)
	if err != nil {
		return nil, fmt.Errorf("list usage sessions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.UsageSessionRow
	for rows.Next() {
		var row sessionports.UsageSessionRow
		if err := rows.Scan(
			&row.ID, &row.Code, &row.Role, &row.Agent, &row.AgentType, &row.Machine, &row.Repo, &row.Adapter,
			&row.ToolAccountID, &row.AccountProvider, &row.AccountLabel, &row.BillingTier,
			&row.Model, &row.Reasoning, &row.StartedAt, &row.EndedAt,
			&row.ContextUsed, &row.ContextMax, &row.ContextNature,
			&row.InTok, &row.OutTok, &row.CRTok, &row.CWTok, &row.CacheWriteReported, &row.Requests, &row.RequestsReported,
		); err != nil {
			return nil, fmt.Errorf("scan usage session: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate usage sessions: %w", err)
	}
	return out, nil
}

// ListSessionSpawnActions returns spawn action metadata for sessionIDs by
// joining through sessions.spawn_action_id (with a target_session_id fallback
// for legacy sessions whose spawn_action_id is NULL).
func (r *SessionRepo) ListSessionSpawnActions(ctx context.Context, sessionIDs []int64) ([]sessionports.SessionSpawnActionRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT session_id, result, requester_handle, origin_thread_id, parameters, content_key_id, owner_user_id
		FROM (
			SELECT s.id AS session_id, a.id AS action_id, a.result, a.requester_handle, a.origin_thread_id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+` AS owner_user_id
			FROM sessions s
			JOIN actions a ON a.id = s.spawn_action_id
			WHERE s.id = ANY($1::bigint[]) AND a.type = $2
			UNION ALL
			SELECT s.id AS session_id, a.id AS action_id, a.result, a.requester_handle, a.origin_thread_id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+` AS owner_user_id
			FROM sessions s
			JOIN actions a ON a.target_session_id = s.id
			WHERE s.id = ANY($1::bigint[]) AND s.spawn_action_id IS NULL AND a.type = $2
		) sub
		ORDER BY session_id ASC, action_id ASC
	`, sessionIDs, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list session spawn actions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.SessionSpawnActionRow
	for rows.Next() {
		var row sessionports.SessionSpawnActionRow
		var keyID *string
		var ownerUserID int64
		if err := rows.Scan(&row.SessionID, &row.ResultRaw, &row.RequesterHandle, &row.OriginThreadID, &row.ParametersRaw, &keyID, &ownerUserID); err != nil {
			return nil, fmt.Errorf("scan session spawn action: %w", err)
		}
		if row.ResultRaw, err = r.crypto.openActionJSON(ownerUserID, "result", keyID, row.ResultRaw); err != nil {
			return nil, err
		}
		if row.ParametersRaw, err = r.crypto.openActionJSON(ownerUserID, "parameters", keyID, row.ParametersRaw); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session spawn actions: %w", err)
	}
	return out, nil
}

// ListThreadSubjectsByIDs returns a map from thread ID to subject for threadIDs.
func (r *SessionRepo) ListThreadSubjectsByIDs(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(threadIDs))
	if len(threadIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, subject, content_key_id FROM threads WHERE id = ANY($1::bigint[])
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list thread subjects: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			tid   int64
			subj  string
			keyID *string
		)
		if err := rows.Scan(&tid, &subj, &keyID); err != nil {
			return nil, fmt.Errorf("scan thread subject: %w", err)
		}
		if subj, err = r.crypto.readThreadText(tid, "subject", keyID, subj); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", tid, err)
		}
		out[tid] = subj
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread subjects: %w", err)
	}
	return out, nil
}

// GetOldestActivityMinute returns the oldest minute retained in activity_minutes.
func (r *SessionRepo) GetOldestActivityMinute(ctx context.Context) (*time.Time, error) {
	q := QuerierFromContext(ctx, r.pool)
	var oldest *time.Time
	if err := q.QueryRow(ctx, `SELECT min(minute) FROM activity_minutes`).Scan(&oldest); err != nil {
		return nil, fmt.Errorf("get oldest activity minute: %w", err)
	}
	return oldest, nil
}

// ListUsageMinuteSamples aggregates token and request counters per (session, bar, reasoning)
// bucket inside [since, until).
func (r *SessionRepo) ListUsageMinuteSamples(
	ctx context.Context,
	sessionIDs []int64,
	since, until time.Time,
	stepSeconds float64,
	maxBar int64,
) (map[int64][]domain.UsageMinuteSample, error) {
	out := make(map[int64][]domain.UsageMinuteSample)
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT session_id,
		       LEAST(GREATEST(FLOOR(EXTRACT(EPOCH FROM minute - $2) / $4)::bigint, 0), $5) AS bar,
		       COALESCE(reasoning, ''),
		       SUM(input_tokens)::bigint, SUM(output_tokens)::bigint,
		       SUM(cache_read_tokens)::bigint,
		       COALESCE(SUM(cache_write_tokens), 0)::bigint,
		       (COUNT(cache_write_tokens) > 0),
		       COALESCE(SUM(requests), 0)::bigint,
		       (COUNT(requests) > 0)
		FROM activity_minutes
		WHERE minute >= $2 AND minute < $3 AND session_id = ANY($1::bigint[])
		GROUP BY session_id, bar, COALESCE(reasoning, '')
		HAVING SUM(input_tokens + output_tokens + cache_read_tokens + COALESCE(cache_write_tokens, 0)) > 0
		    OR COALESCE(SUM(requests), 0) > 0
		ORDER BY session_id, bar, COALESCE(reasoning, '')
	`, sessionIDs, since, until, stepSeconds, maxBar)
	if err != nil {
		return nil, fmt.Errorf("list usage minute samples: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var s domain.UsageMinuteSample
		if err := rows.Scan(&id, &s.Bar, &s.Reasoning, &s.Input, &s.Output, &s.CacheRead, &s.CacheWrite, &s.CacheWriteReported, &s.Requests, &s.RequestsReported); err != nil {
			return nil, fmt.Errorf("scan usage minute sample: %w", err)
		}
		out[id] = append(out[id], s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate usage minute samples: %w", err)
	}
	return out, nil
}

// ListSessionMessageCounts returns non-system message counts per session within
// [since, until) and over the session's lifetime.
func (r *SessionRepo) ListSessionMessageCounts(
	ctx context.Context,
	sessionIDs []int64,
	since, until time.Time,
) (map[int64]sessionports.SessionMessageCounts, error) {
	out := make(map[int64]sessionports.SessionMessageCounts, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT author_session,
		       COUNT(*) FILTER (WHERE created_at >= $2 AND created_at < $3)::bigint,
		       COUNT(*)::bigint
		FROM messages
		WHERE author_session = ANY($1::bigint[])
		  AND kind <> 'system'
		  AND deleted_at IS NULL
		GROUP BY author_session
	`, sessionIDs, since, until)
	if err != nil {
		return nil, fmt.Errorf("list session message counts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sid int64
		var c sessionports.SessionMessageCounts
		if err := rows.Scan(&sid, &c.InWindow, &c.Total); err != nil {
			return nil, fmt.Errorf("scan session message count: %w", err)
		}
		out[sid] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session message counts: %w", err)
	}
	return out, nil
}

// ListOwnerQuotaHistoryInRange returns chronological quota_history readings for
// ownerUserID within [since, until].
func (r *SessionRepo) ListOwnerQuotaHistoryInRange(
	ctx context.Context,
	ownerUserID int64,
	since, until time.Time,
) ([]domain.QuotaHistorySample, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT qh.tool_account_id, ta.provider, qh.scope, qh.window_name,
		       qh.utilization, qh.resets_at, qh.measured_at
		FROM quota_history qh
		JOIN tool_accounts ta ON ta.id = qh.tool_account_id
		WHERE qh.owner_user_id = $1
		  AND qh.measured_at >= $2
		  AND qh.measured_at <= $3
		  AND qh.utilization IS NOT NULL
		ORDER BY qh.measured_at ASC, qh.id ASC
	`, ownerUserID, since, until)
	if err != nil {
		return nil, fmt.Errorf("list owner quota history in range: %w", err)
	}
	defer rows.Close()

	var out []domain.QuotaHistorySample
	for rows.Next() {
		var s domain.QuotaHistorySample
		if err := rows.Scan(&s.ToolAccountID, &s.Provider, &s.Scope, &s.Window, &s.Utilization, &s.ResetsAt, &s.MeasuredAt); err != nil {
			return nil, fmt.Errorf("scan quota history sample: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate owner quota history in range: %w", err)
	}
	return out, nil
}

// ListOwnerAccountUsageSummary aggregates real observed token/request/session
// consumption over the trailing 24h and 7d (plus 7 daily buckets) per account
// and per resolved provider.
func (r *SessionRepo) ListOwnerAccountUsageSummary(
	ctx context.Context,
	ownerUserID int64,
	now time.Time,
) (sessionports.OwnerAccountUsageSummary, error) {
	res := sessionports.OwnerAccountUsageSummary{
		ByAccount:  make(map[int64]sessionports.AccountUsageSummary),
		ByProvider: make(map[string]sessionports.AccountUsageSummary),
	}
	since7d := now.UTC().Add(-7 * 24 * time.Hour)
	since24h := now.UTC().Add(-24 * time.Hour)

	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.tool_account_id,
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
		       (COUNT(am.requests) > 0)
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
	`, ownerUserID, since7d, since24h, now.UTC())
	if err != nil {
		return res, fmt.Errorf("list owner account usage summary: %w", err)
	}
	defer rows.Close()

	acc := newAccountUsageAccumulator()
	for rows.Next() {
		var row accountUsageRow
		if err := rows.Scan(
			&row.accID, &row.accProv, &row.model, &row.agType, &row.adapter,
			&row.dayIdx, &row.is24h, &row.sid,
			&row.inTok, &row.outTok, &row.crTok, &row.cwTok, &row.cwReported, &row.reqs, &row.reqReported,
		); err != nil {
			return res, fmt.Errorf("scan account usage summary: %w", err)
		}
		acc.add(&res, row)
	}
	if err := rows.Err(); err != nil {
		return res, fmt.Errorf("iterate account usage summary: %w", err)
	}
	acc.finalize(&res)
	return res, nil
}

type accountUsageRow struct {
	accID                            *int64
	accProv, model, agType, adapter  string
	dayIdx                           int
	is24h                            bool
	sid, inTok, outTok, crTok, cwTok int64
	cwReported                       bool
	reqs                             int64
	reqReported                      bool
}

type accountUsageAccumulator struct {
	accSess24  map[int64]map[int64]struct{}
	accSess7d  map[int64]map[int64]struct{}
	provSess24 map[string]map[int64]struct{}
	provSess7d map[string]map[int64]struct{}
}

func newAccountUsageAccumulator() *accountUsageAccumulator {
	return &accountUsageAccumulator{
		accSess24:  make(map[int64]map[int64]struct{}),
		accSess7d:  make(map[int64]map[int64]struct{}),
		provSess24: make(map[string]map[int64]struct{}),
		provSess7d: make(map[string]map[int64]struct{}),
	}
}

func (a *accountUsageAccumulator) add(res *sessionports.OwnerAccountUsageSummary, row accountUsageRow) {
	tok := row.inTok + row.outTok + row.crTok + row.cwTok
	if row.accID != nil && *row.accID > 0 {
		id := *row.accID
		sum := res.ByAccount[id]
		applyAccountUsageRow(&sum, row, tok)
		markSessionSet(a.accSess7d, id, row.sid)
		if row.is24h {
			markSessionSet(a.accSess24, id, row.sid)
		}
		res.ByAccount[id] = sum
	} else if prov := domain.ResolveUsageSessionProvider(row.accProv, row.agType, row.adapter); prov != "" {
		sum := res.ByProvider[prov]
		applyAccountUsageRow(&sum, row, tok)
		markSessionSetStr(a.provSess7d, prov, row.sid)
		if row.is24h {
			markSessionSetStr(a.provSess24, prov, row.sid)
		}
		res.ByProvider[prov] = sum
	}
}

func (a *accountUsageAccumulator) finalize(res *sessionports.OwnerAccountUsageSummary) {
	for id, sum := range res.ByAccount {
		sum.Last7d.Sessions = int64(len(a.accSess7d[id]))
		sum.Last24h.Sessions = int64(len(a.accSess24[id]))
		res.ByAccount[id] = sum
	}
	for prov, sum := range res.ByProvider {
		sum.Last7d.Sessions = int64(len(a.provSess7d[prov]))
		sum.Last24h.Sessions = int64(len(a.provSess24[prov]))
		res.ByProvider[prov] = sum
	}
}

func applyAccountUsageRow(sum *sessionports.AccountUsageSummary, row accountUsageRow, tok int64) {
	addAccountBucket(&sum.Last7d, tok, row)
	if row.dayIdx >= 0 && row.dayIdx < 7 {
		sum.Daily7d[row.dayIdx] += tok
	}
	if row.is24h {
		addAccountBucket(&sum.Last24h, tok, row)
	}
}

func addAccountBucket(b *sessionports.AccountUsageBucket, tok int64, row accountUsageRow) {
	b.Tokens += tok
	b.Input += row.inTok
	b.Output += row.outTok
	b.CacheRead += row.crTok
	if row.cwReported {
		b.CacheWrite += row.cwTok
		b.CacheWriteReported = true
	}
	if row.reqReported {
		b.Requests += row.reqs
		b.RequestsReported = true
	}
}

func markSessionSet(m map[int64]map[int64]struct{}, key, sid int64) {
	s, ok := m[key]
	if !ok {
		s = make(map[int64]struct{})
		m[key] = s
	}
	s[sid] = struct{}{}
}

func markSessionSetStr(m map[string]map[int64]struct{}, key string, sid int64) {
	s, ok := m[key]
	if !ok {
		s = make(map[int64]struct{})
		m[key] = s
	}
	s[sid] = struct{}{}
}

// ListUsageCacheMinutes returns the per-minute token counters of the given
// sessions from since minus the cold-reload lookback until until, keeping only
// minutes with a positive token total.
func (r *SessionRepo) ListUsageCacheMinutes(
	ctx context.Context,
	sessionIDs []int64,
	since, until time.Time,
) (map[int64][]domain.UsageCacheMinute, error) {
	out := make(map[int64][]domain.UsageCacheMinute)
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT session_id, minute,
		       SUM(input_tokens)::bigint, SUM(cache_read_tokens)::bigint, COALESCE(SUM(cache_write_tokens), 0)::bigint
		FROM activity_minutes
		WHERE session_id = ANY($1::bigint[])
		  AND minute >= $2 AND minute < $3
		GROUP BY session_id, minute
		HAVING SUM(input_tokens + cache_read_tokens + COALESCE(cache_write_tokens, 0)) > 0
		ORDER BY session_id, minute
	`, sessionIDs, since.Add(-domain.CacheColdReloadLookback), until)
	if err != nil {
		return nil, fmt.Errorf("list usage cache minutes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m domain.UsageCacheMinute
		if err := rows.Scan(&id, &m.Minute, &m.Input, &m.CacheRead, &m.CacheWrite); err != nil {
			return nil, fmt.Errorf("scan usage cache minute: %w", err)
		}
		out[id] = append(out[id], m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate usage cache minutes: %w", err)
	}
	return out, nil
}

// ListOwnerAccountCycleVolumes sums what each queried account consumed over its
// cycle, one entry per query in the same order. An account without activity in
// the cycle has zero tokens and zero sessions; requests are reported only when
// at least one active session in the cycle reports them (matching ListUsageSessions).
func (r *SessionRepo) ListOwnerAccountCycleVolumes(ctx context.Context, ownerUserID int64, cycles []sessionports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	if len(cycles) == 0 {
		return nil, nil
	}
	accounts := make([]int64, len(cycles))
	froms := make([]time.Time, len(cycles))
	tos := make([]time.Time, len(cycles))
	for i, c := range cycles {
		accounts[i], froms[i], tos[i] = c.AccountID, c.From, c.To
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT c.idx,
		       COALESCE(SUM(am.input_tokens + am.output_tokens + am.cache_read_tokens + COALESCE(am.cache_write_tokens, 0)), 0)::bigint,
		       COALESCE(SUM(am.requests), 0)::bigint,
		       COALESCE(BOOL_OR(
		           CASE
		               WHEN am.session_id IS NULL THEN FALSE
		               WHEN sm.tokens_at IS NOT NULL THEN (sm.tokens_request_count IS NOT NULL)
		               ELSE (am.requests IS NOT NULL)
		           END
		       ), FALSE),
		       COUNT(DISTINCT am.session_id)::bigint
		FROM unnest($2::bigint[], $3::timestamptz[], $4::timestamptz[]) WITH ORDINALITY AS c(account_id, from_at, to_at, idx)
		LEFT JOIN (
			SELECT s.id, s.tool_account_id
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE m.owner_user_id = $1
			  AND s.tool_account_id = ANY($2::bigint[])
		) os ON os.tool_account_id = c.account_id
		LEFT JOIN session_metrics sm ON sm.session_id = os.id
		LEFT JOIN activity_minutes am
		       ON am.session_id = os.id AND am.minute >= c.from_at AND am.minute < c.to_at
		GROUP BY c.idx
		ORDER BY c.idx
	`, ownerUserID, accounts, froms, tos)
	if err != nil {
		return nil, fmt.Errorf("list owner account cycle volumes: %w", err)
	}
	defer rows.Close()
	out := make([]domain.UsageCycleVolume, len(cycles))
	for rows.Next() {
		var idx int64
		var v domain.UsageCycleVolume
		if err := rows.Scan(&idx, &v.Tokens, &v.Requests, &v.RequestsReported, &v.Sessions); err != nil {
			return nil, fmt.Errorf("scan account cycle volume: %w", err)
		}
		if idx < 1 || int(idx) > len(out) {
			return nil, fmt.Errorf("account cycle volume index %d out of range", idx)
		}
		out[idx-1] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account cycle volumes: %w", err)
	}
	return out, nil
}
