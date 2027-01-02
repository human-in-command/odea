package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
)

var _ runtimeports.ConnectorBatchRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) GetConnectorSessionGuards(ctx context.Context, sessionIDs []int64) (map[int64]runtimeports.ConnectorSessionGuard, error) {
	out := make(map[int64]runtimeports.ConnectorSessionGuard, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, a.machine_id, s.ended_at IS NOT NULL, sm.context_used,
		       COALESCE(s.model, ''), COALESCE(s.reasoning, ''),
		       s.tool_account_id, s.installation_id,
		       COALESCE(s.adapter, ''), COALESCE(a.agent_type, ''),
		       sm.tokens_at IS NOT NULL,
		       sm.tokens_input, sm.tokens_output, sm.tokens_cache_read, sm.tokens_cache_write,
		       sm.tokens_cache_write_5m, sm.tokens_cache_write_1h, sm.tokens_prompt, sm.tokens_prompt_per_call, sm.tokens_request_count
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		WHERE s.id = ANY($1::bigint[])
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("query connector session guards: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			g                                                                       runtimeports.ConnectorSessionGuard
			hasTokensAt                                                             bool
			inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall *int64
			reqCount                                                                *int
		)
		if err := rows.Scan(
			&g.SessionID, &g.MachineID, &g.Ended, &g.ContextUsed, &g.Model, &g.Reasoning,
			&g.ToolAccountID, &g.InstallationID, &g.Adapter, &g.AgentType,
			&hasTokensAt,
			&inTok, &outTok, &crTok, &cwTok, &cw5mTok, &cw1hTok, &promptTok, &promptPerCall, &reqCount,
		); err != nil {
			return nil, fmt.Errorf("scan connector session guard: %w", err)
		}
		if hasTokensAt {
			g.TokenBaseline = sessionTokenBaselineFromNullable(inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall, reqCount)
		}
		out[g.SessionID] = g
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) GetConversationTokenBaselines(ctx context.Context, sessionIDs []int64) (map[int64]*domain.SessionTokenBaseline, error) {
	out := make(map[int64]*domain.SessionTokenBaseline, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT DISTINCT ON (s.id)
		       s.id,
		       pm.tokens_input, pm.tokens_output, pm.tokens_cache_read, pm.tokens_cache_write,
		       pm.tokens_cache_write_5m, pm.tokens_cache_write_1h, pm.tokens_prompt, pm.tokens_prompt_per_call, pm.tokens_request_count
		FROM sessions s
		JOIN sessions p
		  ON p.agent_id = s.agent_id
		 AND p.session_key = s.session_key
		 AND p.id <> s.id
		JOIN session_metrics pm ON pm.session_id = p.id
		WHERE s.id = ANY($1::bigint[])
		  AND s.session_key IS NOT NULL
		  AND pm.tokens_at IS NOT NULL
		ORDER BY s.id, pm.tokens_at DESC
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("get conversation token baselines (%d sessions): %w", len(sessionIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			sessionID                                                               int64
			inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall *int64
			reqCount                                                                *int
		)
		if err := rows.Scan(&sessionID, &inTok, &outTok, &crTok, &cwTok, &cw5mTok, &cw1hTok, &promptTok, &promptPerCall, &reqCount); err != nil {
			return nil, fmt.Errorf("scan conversation token baseline: %w", err)
		}
		out[sessionID] = sessionTokenBaselineFromNullable(inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall, reqCount)
	}
	return out, rows.Err()
}

func intPtrToInt64(v *int) *int64 {
	if v == nil {
		return nil
	}
	x := int64(*v)
	return &x
}

func textPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefPtrStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func buildSessionMetricsInsert() string {
	return `
		INSERT INTO session_metrics (
			session_id, context_used, context_max,
			context_max_source, context_max_reliability, context_max_note,
			tokens_input, tokens_output, tokens_cache_read, tokens_cache_write,
			tokens_cache_write_5m, tokens_cache_write_1h, tokens_prompt, tokens_prompt_per_call,
			tokens_request_count, tokens_at,
			nature, metric_state, metric_reason, measured_at, measured_for, context_used_min
		)
		SELECT * FROM unnest(
			$1::bigint[], $2::bigint[], $3::bigint[],
			$4::text[], $5::text[], $6::text[],
			$7::bigint[], $8::bigint[], $9::bigint[], $10::bigint[],
			$11::bigint[], $12::bigint[], $13::bigint[], $14::bigint[],
			$15::bigint[], $16::timestamptz[],
			$17::text[], $18::text[], $19::text[], $20::timestamptz[], $21::timestamptz[], $22::bigint[]
		)
	`
}

func buildSessionMetricsInsertValues() string {
	return `
		INSERT INTO session_metrics (
			session_id, context_used, context_max,
			context_max_source, context_max_reliability, context_max_note,
			tokens_input, tokens_output, tokens_cache_read, tokens_cache_write,
			tokens_cache_write_5m, tokens_cache_write_1h, tokens_prompt, tokens_prompt_per_call,
			tokens_request_count, tokens_at,
			nature, metric_state, metric_reason, measured_at, measured_for, context_used_min
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
	`
}

func buildSessionMetricsOnConflict() string {
	return `
		ON CONFLICT (session_id) DO UPDATE
		SET context_used = COALESCE(EXCLUDED.context_used, session_metrics.context_used),
		    context_max = COALESCE(EXCLUDED.context_max, session_metrics.context_max),
		    context_max_source = CASE WHEN EXCLUDED.context_max IS NOT NULL THEN EXCLUDED.context_max_source ELSE session_metrics.context_max_source END,
		    context_max_reliability = CASE WHEN EXCLUDED.context_max IS NOT NULL THEN EXCLUDED.context_max_reliability ELSE session_metrics.context_max_reliability END,
		    context_max_note = CASE WHEN EXCLUDED.context_max IS NOT NULL THEN EXCLUDED.context_max_note ELSE session_metrics.context_max_note END,
		    tokens_input = COALESCE(EXCLUDED.tokens_input, session_metrics.tokens_input),
		    tokens_output = COALESCE(EXCLUDED.tokens_output, session_metrics.tokens_output),
		    tokens_cache_read = COALESCE(EXCLUDED.tokens_cache_read, session_metrics.tokens_cache_read),
		    tokens_cache_write = COALESCE(EXCLUDED.tokens_cache_write, session_metrics.tokens_cache_write),
		    tokens_cache_write_5m = COALESCE(EXCLUDED.tokens_cache_write_5m, session_metrics.tokens_cache_write_5m),
		    tokens_cache_write_1h = COALESCE(EXCLUDED.tokens_cache_write_1h, session_metrics.tokens_cache_write_1h),
		    tokens_prompt = COALESCE(EXCLUDED.tokens_prompt, session_metrics.tokens_prompt),
		    tokens_prompt_per_call = COALESCE(EXCLUDED.tokens_prompt_per_call, session_metrics.tokens_prompt_per_call),
		    tokens_request_count = COALESCE(EXCLUDED.tokens_request_count, session_metrics.tokens_request_count),
		    tokens_at = COALESCE(EXCLUDED.tokens_at, session_metrics.tokens_at),
		    nature = COALESCE(EXCLUDED.nature, session_metrics.nature),
		    metric_state = COALESCE(EXCLUDED.metric_state, session_metrics.metric_state),
		    metric_reason = EXCLUDED.metric_reason,
		    measured_at = COALESCE(EXCLUDED.measured_at, session_metrics.measured_at),
		    measured_for = COALESCE(EXCLUDED.measured_for, session_metrics.measured_for),
		    context_used_min = CASE
		        WHEN EXCLUDED.context_used_min IS NOT NULL THEN LEAST(COALESCE(session_metrics.context_used_min, EXCLUDED.context_used_min), EXCLUDED.context_used_min)
		        ELSE session_metrics.context_used_min
		    END
	`
}

// Session IDs must be distinct: one upsert cannot touch a row twice.
func (r *OrchestrationRepo) UpsertSessionMetricsBatch(ctx context.Context, recs []domain.SessionMetricRecord) error {
	if len(recs) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	// Fixed lock order, so two overlapping batches cannot deadlock each other.
	recs = slices.Clone(recs)
	slices.SortFunc(recs, func(a, b domain.SessionMetricRecord) int { return cmp.Compare(a.SessionID, b.SessionID) })
	n := len(recs)
	ids := make([]int64, n)
	ctxUsed := make([]*int64, n)
	ctxUsedMin := make([]*int64, n)
	ctxMax := make([]*int64, n)
	ctxSrc := make([]*string, n)
	ctxRel := make([]*string, n)
	ctxNote := make([]*string, n)
	tIn := make([]*int64, n)
	tOut := make([]*int64, n)
	tCR := make([]*int64, n)
	tCW := make([]*int64, n)
	tCW5m := make([]*int64, n)
	tCW1h := make([]*int64, n)
	tPromptTok := make([]*int64, n)
	tPrompt := make([]*int64, n)
	tReq := make([]*int64, n)
	tAt := make([]*time.Time, n)
	nature := make([]*string, n)
	mState := make([]*string, n)
	mReason := make([]*string, n)
	measuredAt := make([]*time.Time, n)
	measuredFor := make([]*time.Time, n)
	var (
		metaIDs    []int64
		metaModel  []*string
		metaReas   []*string
		metaCaps   []*string
		metaInstID []*int64
		metaAccID  []*int64
		metaSeen   []*time.Time
	)
	for i, rec := range recs {
		ids[i] = rec.SessionID
		ctxUsed[i], ctxMax[i] = intPtrToInt64(rec.ContextUsed), intPtrToInt64(rec.ContextMax)
		ctxUsedMin[i] = intPtrToInt64(domain.SessionMetricFillCandidate(rec))
		ctxSrc[i] = textPtr(derefPtrStr(rec.ContextMaxSource))
		ctxRel[i] = textPtr(derefPtrStr(rec.ContextMaxReliability))
		ctxNote[i] = textPtr(derefPtrStr(rec.ContextMaxNote))
		tIn[i], tOut[i], tCR[i], tCW[i] = rec.TokensInput, rec.TokensOutput, rec.TokensCacheRead, rec.TokensCacheWrite
		tCW5m[i], tCW1h[i], tPromptTok[i], tPrompt[i] = rec.TokensCacheWrite5m, rec.TokensCacheWrite1h, rec.TokensPrompt, rec.TokensPromptPerCall
		tReq[i] = intPtrToInt64(rec.TokensRequestCount)
		tAt[i] = rec.TokensAt
		nature[i], mState[i], mReason[i] = textPtr(rec.Nature), textPtr(rec.MetricState), textPtr(rec.MetricReason)
		measuredAt[i], measuredFor[i] = rec.MeasuredAt, rec.MeasuredFor
		if rec.Model != "" || rec.Reasoning != "" || len(rec.Capabilities) > 0 || rec.InstallationID != nil || rec.ToolAccountID != nil {
			metaIDs = append(metaIDs, rec.SessionID)
			metaModel = append(metaModel, textPtr(rec.Model))
			metaReas = append(metaReas, textPtr(rec.Reasoning))
			var caps *string
			if len(rec.Capabilities) > 0 {
				c := string(rec.Capabilities)
				caps = &c
			}
			metaCaps = append(metaCaps, caps)
			metaInstID = append(metaInstID, rec.InstallationID)
			metaAccID = append(metaAccID, rec.ToolAccountID)
			metaSeen = append(metaSeen, rec.MeasuredAt)
		}
	}
	if _, err := q.Exec(ctx, buildSessionMetricsInsert()+buildSessionMetricsOnConflict(), ids, ctxUsed, ctxMax, ctxSrc, ctxRel, ctxNote, tIn, tOut, tCR, tCW, tCW5m, tCW1h, tPromptTok, tPrompt, tReq, tAt, nature, mState, mReason, measuredAt, measuredFor, ctxUsedMin); err != nil {
		return fmt.Errorf("batch upsert session metrics (%d sessions): %w", n, err)
	}
	if len(metaIDs) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `
		UPDATE sessions s
		SET model = COALESCE(v.model, s.model),
		    reasoning = COALESCE(v.reasoning, s.reasoning),
		    capabilities = COALESCE(v.caps::jsonb, s.capabilities),
		    installation_id = COALESCE(s.installation_id, v.inst_id),
		    tool_account_id = COALESCE(s.tool_account_id, v.acc_id),
		    last_seen_at = COALESCE(v.seen, s.last_seen_at)
		FROM unnest($1::bigint[], $2::text[], $3::text[], $4::text[], $5::bigint[], $6::bigint[], $7::timestamptz[])
		     AS v(id, model, reasoning, caps, inst_id, acc_id, seen)
		WHERE s.id = v.id
	`, metaIDs, metaModel, metaReas, metaCaps, metaInstID, metaAccID, metaSeen); err != nil {
		return fmt.Errorf("batch update session metadata (%d sessions): %w", len(metaIDs), err)
	}
	return nil
}

// Records must have distinct (session_id, minute) pairs: one upsert cannot touch a row twice.
func (r *OrchestrationRepo) UpsertActivityMinutesBatch(ctx context.Context, recs []domain.ActivityMinuteRecord) error {
	if len(recs) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	// Fixed lock order, so two overlapping batches cannot deadlock each other.
	recs = slices.Clone(recs)
	slices.SortFunc(recs, func(a, b domain.ActivityMinuteRecord) int {
		if c := cmp.Compare(a.SessionID, b.SessionID); c != 0 {
			return c
		}
		return a.Minute.Compare(b.Minute)
	})
	n := len(recs)
	ids := make([]int64, n)
	minutes := make([]time.Time, n)
	work := make([]int32, n)
	in, out, cr := make([]int64, n), make([]int64, n), make([]int64, n)
	cw := make([]*int64, n)
	cw5m := make([]*int64, n)
	cw1h := make([]*int64, n)
	promptTok := make([]*int64, n)
	promptPerCall := make([]*int64, n)
	req := make([]*int32, n)
	reasonings := make([]*string, n)
	for i, rec := range recs {
		ids[i] = rec.SessionID
		minutes[i] = rec.Minute.UTC().Truncate(time.Minute)
		work[i] = int32(rec.WorkingSeconds)
		in[i], out[i], cr[i] = rec.InputTokens, rec.OutputTokens, rec.CacheReadTokens
		cw[i] = rec.CacheWriteTokens
		cw5m[i], cw1h[i], promptTok[i], promptPerCall[i] = rec.CacheWrite5mTokens, rec.CacheWrite1hTokens, rec.PromptTokens, rec.PromptTokensPerCall
		if rec.Requests != nil {
			v := int32(*rec.Requests)
			req[i] = &v
		}
		reasonings[i] = textPtr(domain.NormalizeUsageReasoning(rec.Reasoning))
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO activity_minutes (
			`+activityMinuteColumnsSQL+`
		)
		SELECT * FROM unnest(
			$1::bigint[], $2::timestamptz[], $3::int[],
			$4::bigint[], $5::bigint[], $6::bigint[], $7::bigint[],
			$8::bigint[], $9::bigint[], $10::bigint[], $11::bigint[],
			$12::int[], $13::text[]
		)
		`+activityMinuteUpsertSQL+`
	`, ids, minutes, work, in, out, cr, cw, cw5m, cw1h, promptTok, promptPerCall, req, reasonings); err != nil {
		return fmt.Errorf("batch upsert activity minutes (%d rows): %w", n, err)
	}
	return nil
}
