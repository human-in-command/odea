package postgres

// Orchestration runtime repository: machine inventory and folders, session metrics
// and activity, auto-successor config, served welcomes and tool connections.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"strings"
	"time"
)

func (r *OrchestrationRepo) ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, machine_id, kind, key, state, decided_at, decided_by
		FROM inventory_choices
		WHERE machine_id = $1
		ORDER BY kind ASC, key ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list inventory choices for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	out := make([]domain.InventoryChoice, 0)
	for rows.Next() {
		var c domain.InventoryChoice
		if err := rows.Scan(&c.ID, &c.MachineID, &c.Kind, &c.Key, &c.State, &c.DecidedAt, &c.DecidedBy); err != nil {
			return nil, fmt.Errorf("scan inventory choice: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListInventoryChoicesByMachines is ListInventoryChoicesByMachine for several
// machines in one query (#1435); each machine keeps the same kind, key order.
func (r *OrchestrationRepo) ListInventoryChoicesByMachines(ctx context.Context, machineIDs []int64) (map[int64][]domain.InventoryChoice, error) {
	out := make(map[int64][]domain.InventoryChoice, len(machineIDs))
	if len(machineIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, machine_id, kind, key, state, decided_at, decided_by
		FROM inventory_choices
		WHERE machine_id = ANY($1::bigint[])
		ORDER BY machine_id ASC, kind ASC, key ASC
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list inventory choices for %d machines: %w", len(machineIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		var c domain.InventoryChoice
		if err := rows.Scan(&c.ID, &c.MachineID, &c.Kind, &c.Key, &c.State, &c.DecidedAt, &c.DecidedBy); err != nil {
			return nil, fmt.Errorf("scan inventory choice: %w", err)
		}
		out[c.MachineID] = append(out[c.MachineID], c)
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) UpsertInventoryChoice(ctx context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.InventoryChoice
	err := q.QueryRow(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (machine_id, kind, key) DO UPDATE
		SET state = EXCLUDED.state,
		    decided_at = EXCLUDED.decided_at,
		    decided_by = EXCLUDED.decided_by
		RETURNING id, machine_id, kind, key, state, decided_at, decided_by
	`, c.MachineID, c.Kind, c.Key, c.State, c.DecidedAt, c.DecidedBy).Scan(
		&out.ID, &out.MachineID, &out.Kind, &out.Key, &out.State, &out.DecidedAt, &out.DecidedBy,
	)
	if err != nil {
		return domain.InventoryChoice{}, fmt.Errorf("upsert inventory choice (%s/%s): %w", c.Kind, c.Key, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ListMachineFolders(ctx context.Context, machineID int64, limit int) ([]string, error) {
	q := QuerierFromContext(ctx, r.pool)
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.Query(ctx, `
		SELECT s.cwd
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		WHERE a.machine_id = $1
		  AND s.cwd IS NOT NULL
		  AND length(trim(s.cwd)) > 0
		GROUP BY s.cwd
		ORDER BY MAX(s.last_seen_at) DESC
		LIMIT $2
	`, machineID, limit)
	if err != nil {
		return nil, fmt.Errorf("list folders for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	folders := make([]string, 0)
	for rows.Next() {
		var folder string
		if err := rows.Scan(&folder); err != nil {
			return nil, fmt.Errorf("scan machine folder: %w", err)
		}
		folders = append(folders, folder)
	}
	return folders, rows.Err()
}

func (r *OrchestrationRepo) UpsertSessionMetrics(ctx context.Context, rec domain.SessionMetricRecord) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, buildSessionMetricsInsertValues()+buildSessionMetricsOnConflict(),
		rec.SessionID, rec.ContextUsed, rec.ContextMax,
		textPtr(derefPtrStr(rec.ContextMaxSource)), textPtr(derefPtrStr(rec.ContextMaxReliability)), textPtr(derefPtrStr(rec.ContextMaxNote)),
		rec.TokensInput, rec.TokensOutput, rec.TokensCacheRead, rec.TokensCacheWrite,
		rec.TokensCacheWrite5m, rec.TokensCacheWrite1h, rec.TokensPrompt, rec.TokensPromptPerCall,
		rec.TokensRequestCount, rec.TokensAt,
		nullableText(rec.Nature), nullableText(rec.MetricState), nullableText(rec.MetricReason),
		rec.MeasuredAt, rec.MeasuredFor, intPtrToInt64(domain.SessionMetricFillCandidate(rec)),
	)
	if err != nil {
		return fmt.Errorf("upsert session metrics for session %d: %w", rec.SessionID, err)
	}
	if rec.Model != "" || rec.Reasoning != "" || len(rec.Capabilities) > 0 || rec.InstallationID != nil || rec.ToolAccountID != nil {
		_, err = q.Exec(ctx, `
			UPDATE sessions
			SET model = COALESCE($2, model),
			    reasoning = COALESCE($3, reasoning),
			    capabilities = COALESCE($4, capabilities),
			    installation_id = COALESCE(installation_id, $5),
			    tool_account_id = COALESCE(tool_account_id, $6),
			    last_seen_at = COALESCE($7, last_seen_at)
			WHERE id = $1
		`, rec.SessionID, nullableText(rec.Model), nullableText(rec.Reasoning), nullableJSON(rec.Capabilities), rec.InstallationID, rec.ToolAccountID, rec.MeasuredAt)
		if err != nil {
			return fmt.Errorf("update session metadata for session %d: %w", rec.SessionID, err)
		}
	}
	return nil
}

func (r *OrchestrationRepo) GetSessionTokenBaseline(ctx context.Context, sessionID int64) (*domain.SessionTokenBaseline, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall *int64
		reqCount                                                                *int
	)
	err := q.QueryRow(ctx, `
		SELECT tokens_input, tokens_output, tokens_cache_read, tokens_cache_write,
		       tokens_cache_write_5m, tokens_cache_write_1h, tokens_prompt, tokens_prompt_per_call, tokens_request_count
		FROM session_metrics
		WHERE session_id = $1 AND tokens_at IS NOT NULL
	`, sessionID).Scan(&inTok, &outTok, &crTok, &cwTok, &cw5mTok, &cw1hTok, &promptTok, &promptPerCall, &reqCount)
	if err == nil {
		return sessionTokenBaselineFromNullable(inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall, reqCount), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get session token baseline for session %d: %w", sessionID, err)
	}

	// On first send for a relaunched conversation (same agent + session_key),
	// start from the previous session's cumulative counters to avoid double counting.
	err = q.QueryRow(ctx, `
		SELECT pm.tokens_input, pm.tokens_output, pm.tokens_cache_read, pm.tokens_cache_write,
		       pm.tokens_cache_write_5m, pm.tokens_cache_write_1h, pm.tokens_prompt, pm.tokens_prompt_per_call, pm.tokens_request_count
		FROM sessions s
		JOIN sessions p
		  ON p.agent_id = s.agent_id
		 AND p.session_key = s.session_key
		 AND p.id <> s.id
		JOIN session_metrics pm ON pm.session_id = p.id
		WHERE s.id = $1
		  AND s.session_key IS NOT NULL
		  AND pm.tokens_at IS NOT NULL
		ORDER BY pm.tokens_at DESC
		LIMIT 1
	`, sessionID).Scan(&inTok, &outTok, &crTok, &cwTok, &cw5mTok, &cw1hTok, &promptTok, &promptPerCall, &reqCount)
	if err == nil {
		return sessionTokenBaselineFromNullable(inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall, reqCount), nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return nil, fmt.Errorf("get conversation token baseline for session %d: %w", sessionID, err)
}

func sessionTokenBaselineFromNullable(inTok, outTok, crTok, cwTok, cw5mTok, cw1hTok, promptTok, promptPerCall *int64, reqCount *int) *domain.SessionTokenBaseline {
	b := &domain.SessionTokenBaseline{
		CacheWrite:          cwTok,
		CacheWrite5m:        cw5mTok,
		CacheWrite1h:        cw1hTok,
		PromptTokens:        promptTok,
		PromptTokensPerCall: promptPerCall,
		Requests:            reqCount,
	}
	if inTok != nil {
		b.Input = *inTok
	}
	if outTok != nil {
		b.Output = *outTok
	}
	if crTok != nil {
		b.CacheRead = *crTok
	}
	return b
}

func (r *OrchestrationRepo) UpsertActivityMinute(ctx context.Context, rec domain.ActivityMinuteRecord) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		INSERT INTO activity_minutes (
			session_id, minute, working_seconds,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
			cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens, prompt_tokens_per_call,
			requests, reasoning
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13, ''))
		ON CONFLICT (session_id, minute) DO UPDATE
		SET working_seconds = activity_minutes.working_seconds + EXCLUDED.working_seconds,
		    input_tokens = activity_minutes.input_tokens + EXCLUDED.input_tokens,
		    output_tokens = activity_minutes.output_tokens + EXCLUDED.output_tokens,
		    cache_read_tokens = activity_minutes.cache_read_tokens + EXCLUDED.cache_read_tokens,
		    cache_write_tokens = CASE
		        WHEN activity_minutes.cache_write_tokens IS NULL AND EXCLUDED.cache_write_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_tokens, 0) + COALESCE(EXCLUDED.cache_write_tokens, 0)
		    END,
		    cache_write_5m_tokens = CASE
		        WHEN activity_minutes.cache_write_5m_tokens IS NULL AND EXCLUDED.cache_write_5m_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_5m_tokens, 0) + COALESCE(EXCLUDED.cache_write_5m_tokens, 0)
		    END,
		    cache_write_1h_tokens = CASE
		        WHEN activity_minutes.cache_write_1h_tokens IS NULL AND EXCLUDED.cache_write_1h_tokens IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.cache_write_1h_tokens, 0) + COALESCE(EXCLUDED.cache_write_1h_tokens, 0)
		    END,
		    prompt_tokens = CASE
		        WHEN activity_minutes.prompt_tokens IS NULL AND EXCLUDED.prompt_tokens IS NULL THEN NULL
		        WHEN activity_minutes.prompt_tokens IS NOT NULL AND EXCLUDED.prompt_tokens IS NOT NULL
		            THEN activity_minutes.prompt_tokens + EXCLUDED.prompt_tokens
		        WHEN activity_minutes.prompt_tokens IS NULL AND COALESCE(activity_minutes.requests, 0) = 0
		            THEN EXCLUDED.prompt_tokens
		        WHEN EXCLUDED.prompt_tokens IS NULL AND COALESCE(EXCLUDED.requests, 0) = 0
		            THEN activity_minutes.prompt_tokens
		        ELSE NULL
		    END,
		    prompt_tokens_per_call = CASE
		        WHEN activity_minutes.prompt_tokens_per_call IS NULL AND EXCLUDED.prompt_tokens_per_call IS NULL THEN NULL
		        WHEN activity_minutes.prompt_tokens_per_call IS NULL THEN EXCLUDED.prompt_tokens_per_call
		        WHEN EXCLUDED.prompt_tokens_per_call IS NULL THEN activity_minutes.prompt_tokens_per_call
		        WHEN COALESCE(activity_minutes.requests, 0)::bigint + COALESCE(EXCLUDED.requests, 0)::bigint > 0 THEN
		            (
		                COALESCE(activity_minutes.prompt_tokens_per_call, 0) * COALESCE(activity_minutes.requests, 0)::bigint +
		                COALESCE(EXCLUDED.prompt_tokens_per_call, 0) * COALESCE(EXCLUDED.requests, 0)::bigint
		            ) / (COALESCE(activity_minutes.requests, 0)::bigint + COALESCE(EXCLUDED.requests, 0)::bigint)
		        ELSE EXCLUDED.prompt_tokens_per_call
		    END,
		    requests = CASE
		        WHEN activity_minutes.requests IS NULL AND EXCLUDED.requests IS NULL THEN NULL
		        ELSE COALESCE(activity_minutes.requests, 0) + COALESCE(EXCLUDED.requests, 0)
		    END,
		    reasoning = COALESCE(activity_minutes.reasoning, EXCLUDED.reasoning)
	`,
		rec.SessionID, rec.Minute.UTC().Truncate(time.Minute),
		rec.WorkingSeconds, rec.InputTokens, rec.OutputTokens,
		rec.CacheReadTokens, rec.CacheWriteTokens,
		rec.CacheWrite5mTokens, rec.CacheWrite1hTokens, rec.PromptTokens, rec.PromptTokensPerCall,
		rec.Requests,
		domain.NormalizeUsageReasoning(rec.Reasoning),
	)
	if err != nil {
		return fmt.Errorf("upsert activity minute for session %d: %w", rec.SessionID, err)
	}
	return nil
}

func (r *OrchestrationRepo) GetUserAutoSuccessorConfig(ctx context.Context, userID int64) (domain.UserAutoSuccessorConfig, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		enabled   bool
		threshold *int
	)
	err := q.QueryRow(ctx, `
		SELECT auto_successor, auto_successor_threshold
		FROM users
		WHERE id = $1
	`, userID).Scan(&enabled, &threshold)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.UserAutoSuccessorConfig{}, domain.ErrNotFound
		}
		return domain.UserAutoSuccessorConfig{}, fmt.Errorf("get auto-successor config for user %d: %w", userID, err)
	}
	cfg := domain.UserAutoSuccessorConfig{
		Enabled:   enabled,
		Threshold: domain.DefaultAutoSuccessorThreshold,
	}
	if threshold != nil && *threshold > 0 {
		cfg.Threshold = *threshold
	}
	return cfg, nil
}

func (r *OrchestrationRepo) UpsertServedWelcome(ctx context.Context, sw domain.ServedWelcome) (domain.ServedWelcome, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.ServedWelcome
	err := q.QueryRow(ctx, `
		INSERT INTO served_welcomes (
			session_id, tool, source, body, characters, bytes, max_characters, max_bytes, is_short, served_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (session_id) DO UPDATE
		SET tool = EXCLUDED.tool,
		    source = EXCLUDED.source,
		    body = EXCLUDED.body,
		    characters = EXCLUDED.characters,
		    bytes = EXCLUDED.bytes,
		    max_characters = EXCLUDED.max_characters,
		    max_bytes = EXCLUDED.max_bytes,
		    is_short = EXCLUDED.is_short,
		    served_at = EXCLUDED.served_at
		RETURNING session_id, tool, source, body, characters, bytes, max_characters, max_bytes, is_short, served_at
	`, sw.SessionID, sw.Tool, sw.Source, sw.Body, sw.Characters, sw.Bytes, sw.MaxCharacters, sw.MaxBytes, sw.IsShort, sw.ServedAt).Scan(
		&out.SessionID, &out.Tool, &out.Source, &out.Body, &out.Characters,
		&out.Bytes, &out.MaxCharacters, &out.MaxBytes, &out.IsShort, &out.ServedAt,
	)
	if err != nil {
		return domain.ServedWelcome{}, fmt.Errorf("upsert served welcome for session %d: %w", sw.SessionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetSessionRepositoryInfo(ctx context.Context, sessionID int64) (domain.SessionRepositoryInfo, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		info     domain.SessionRepositoryInfo
		repoRoot *string
		repoName *string
	)
	err := q.QueryRow(ctx, `
		SELECT s.id, a.machine_id, m.owner_user_id, s.ended_at, s.end_prompt_at,
		       a.repo, s.repo_root, s.repository_id, rep.display_name
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN repositories rep ON rep.id = s.repository_id
		WHERE s.id = $1
	`, sessionID).Scan(
		&info.SessionID, &info.MachineID, &info.OwnerUserID, &info.EndedAt, &info.EndPromptAt,
		&info.Repo, &repoRoot, &info.RepositoryID, &repoName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionRepositoryInfo{}, domain.ErrNotFound
		}
		return domain.SessionRepositoryInfo{}, fmt.Errorf("get session repository info %d: %w", sessionID, err)
	}
	if repoRoot != nil {
		info.RepoRoot = *repoRoot
	}
	if repoName != nil {
		info.RepositoryName = *repoName
	}
	return info, nil
}

func (r *OrchestrationRepo) MarkSessionEndPrompted(ctx context.Context, sessionID int64, now time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE sessions
		SET end_prompt_at = $2
		WHERE id = $1 AND end_prompt_at IS NULL
	`, sessionID, now)
	if err != nil {
		return false, fmt.Errorf("mark session %d end prompted: %w", sessionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// keepRaisedOutageSQL assigns the columns of a new report over the stored one, except
// when the tool says "unknown" about a tool stored as disconnected: nothing is drawn from
// "unknown" (connector contract), so the outage stays as it was.
func keepRaisedOutageSQL(columns ...string) string {
	sets := make([]string, 0, len(columns))
	for _, c := range columns {
		sets = append(sets, c+" = CASE WHEN EXCLUDED.state = 'unknown' AND tool_connections.state = 'disconnected'"+
			" THEN tool_connections."+c+" ELSE EXCLUDED."+c+" END")
	}
	return strings.Join(sets, ", ")
}

func (r *OrchestrationRepo) UpsertToolConnection(ctx context.Context, tc domain.ToolConnection) (domain.ToolConnection, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out    domain.ToolConnection
		reason *string
		source *string
	)
	err := q.QueryRow(ctx, `
		INSERT INTO tool_connections (
			machine_id, tool, state, since, expires_on, reconnect, reason, source, pending, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (machine_id, tool) DO UPDATE
		SET `+keepRaisedOutageSQL("state", "since", "expires_on", "reconnect", "reason", "source", "pending")+`,
		    updated_at = EXCLUDED.updated_at
		RETURNING machine_id, tool, state, since, expires_on, reconnect, reason, source, pending, updated_at
	`, tc.MachineID, tc.Tool, tc.State, tc.Since, tc.ExpiresOn, tc.Reconnect,
		nullableText(tc.Reason), nullableText(tc.Source), tc.Pending, tc.UpdatedAt).Scan(
		&out.MachineID, &out.Tool, &out.State, &out.Since, &out.ExpiresOn,
		&out.Reconnect, &reason, &source, &out.Pending, &out.UpdatedAt,
	)
	if err != nil {
		return domain.ToolConnection{}, fmt.Errorf("upsert tool connection (%d/%s): %w", tc.MachineID, tc.Tool, err)
	}
	if reason != nil {
		out.Reason = *reason
	}
	if source != nil {
		out.Source = *source
	}
	return out, nil
}

func (r *OrchestrationRepo) ListToolConnectionsByMachine(ctx context.Context, machineID int64) ([]domain.ToolConnection, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT machine_id, tool, state, since, expires_on, reconnect, reason, source, pending, updated_at
		FROM tool_connections
		WHERE machine_id = $1
		ORDER BY tool ASC
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list tool connections for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	out := make([]domain.ToolConnection, 0)
	for rows.Next() {
		var (
			tc     domain.ToolConnection
			reason *string
			source *string
		)
		if err := rows.Scan(
			&tc.MachineID, &tc.Tool, &tc.State, &tc.Since, &tc.ExpiresOn,
			&tc.Reconnect, &reason, &source, &tc.Pending, &tc.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tool connection: %w", err)
		}
		if reason != nil {
			tc.Reason = *reason
		}
		if source != nil {
			tc.Source = *source
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// ListSessionMeasures reads the stored measures of the given sessions, with the
// open compaction request and the models their machine declares.
func (r *OrchestrationRepo) ListSessionMeasures(ctx context.Context, sessionIDs []int64) ([]domain.SessionMeasure, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT s.id, a.agent_type, s.model, s.last_seen_at,
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
		       (SELECT act.id FROM actions act
		         WHERE act.target_session_id = s.id
		           AND act.type = $2
		           AND act.finished_at IS NULL
		         ORDER BY act.requested_at DESC, act.id DESC LIMIT 1),
		       (SELECT jsonb_object_agg(LOWER(i.tool), i.capabilities->'models')
		          FROM installations i
		         WHERE i.machine_id = a.machine_id
		           AND i.capabilities->'models' IS NOT NULL)
		  FROM sessions s
		  JOIN agents a ON a.id = s.agent_id
		  LEFT JOIN session_metrics sm ON sm.session_id = s.id
		 WHERE s.id = ANY($1::bigint[])
		 ORDER BY s.id
	`, sessionIDs, domain.ActionTypeSessionCompact)
	if err != nil {
		return nil, fmt.Errorf("list session measures: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SessionMeasure, 0, len(sessionIDs))
	for rows.Next() {
		var m domain.SessionMeasure
		if err := rows.Scan(&m.SessionID, &m.AgentType, &m.Model, &m.LastSeenAt,
			&m.ContextUsed, &m.ContextMax, &m.Nature, &m.State, &m.Reason, &m.MeasuredAt, &m.MeasuredFor,
			&m.CompactionRequested, &m.DeclaredByTool); err != nil {
			return nil, fmt.Errorf("scan session measure: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
