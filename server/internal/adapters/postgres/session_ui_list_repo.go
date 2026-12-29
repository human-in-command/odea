package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionUIListRepository = (*SessionRepo)(nil)

// ListUISessions returns active and recently ended (or hibernated) sessions
// owned by ownerUserID ordered by open status then session ID.
func (r *SessionRepo) ListUISessions(ctx context.Context, ownerUserID int64) ([]sessionports.UISessionListRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, uiSessionsListQuery(), ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list ui sessions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.UISessionListRow
	for rows.Next() {
		var (
			sr             sessionports.UISessionListRow
			handoffNote    *string
			handoffKeyID   *string
			handoffOwnerID int64
			spawnKeyID     *string
			spawnOwnerID   int64
		)
		if err := rows.Scan(
			&sr.ID, &sr.AgentID, &sr.MachineID, &sr.InstallationID,
			&sr.RepositoryID, &sr.RepoRemote, &sr.RepoRoot, &sr.AgentRepo,
			&sr.Code, &sr.Role, &sr.Agent, &sr.Handle, &sr.Machine, &sr.AgentType, &sr.Adapter, &sr.Repo,
			&sr.CWD,
			&sr.StartedAt, &sr.EndedAt, &sr.EndReason, &sr.LastSeenAt,
			&sr.Model, &sr.Reasoning, &sr.ToolAccountID, &sr.AccountProvider, &sr.AccountLabel, &sr.BillingTier, &sr.DelivBlocked,
			&sr.Deliverer, &sr.HeartbeatAt, &sr.Caps,
			&sr.CtxUsed, &sr.CtxMax, &sr.MNature, &sr.MState, &sr.MReason, &sr.MMeasuredAt, &sr.MMeasuredFor,
			&sr.TokensInput, &sr.TokensOutput, &sr.TokensCacheRead, &sr.TokensCacheWrite, &sr.TokensCacheWrite5m, &sr.TokensCacheWrite1h, &sr.TokensRequests,
			&sr.HandoffID, &sr.HandoffState, &handoffNote, &sr.HandoffTrigger, &sr.HandoffReason, &handoffKeyID, &handoffOwnerID,
			&sr.SpawnActionID, &sr.SpawnActionType, &sr.SpawnParameters, &spawnKeyID, &spawnOwnerID,
			&sr.SecretBound,
		); err != nil {
			return nil, fmt.Errorf("scan ui session row: %w", err)
		}
		if sr.HandoffID != nil {
			if handoffNote, err = r.crypto.openHandoffOptText(handoffOwnerID, "handoff_note", handoffKeyID, handoffNote); err != nil {
				return nil, fmt.Errorf("open handoff %d note: %w", *sr.HandoffID, err)
			}
			if sr.HandoffReason, err = r.crypto.openHandoffOptText(handoffOwnerID, "reason", handoffKeyID, sr.HandoffReason); err != nil {
				return nil, fmt.Errorf("open handoff %d reason: %w", *sr.HandoffID, err)
			}
			hasNote := handoffNote != nil && *handoffNote != ""
			sr.HandoffHasNote = &hasNote
		}
		if sr.SpawnParameters, err = r.crypto.openActionJSON(spawnOwnerID, "parameters", spawnKeyID, sr.SpawnParameters); err != nil {
			return nil, fmt.Errorf("open session %d spawn parameters: %w", sr.ID, err)
		}
		out = append(out, sr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ui sessions: %w", err)
	}
	return out, nil
}

// ListAgentThreadParticipations returns thread participations for the given agentIDs.
func (r *SessionRepo) ListAgentThreadParticipations(ctx context.Context, agentIDs []int64) ([]sessionports.AgentThreadParticipationRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tp.agent_id, t.id, t.subject, t.content_key_id, t.state, tp.session_id
		FROM thread_participants tp
		JOIN threads t ON t.id = tp.thread_id
		WHERE tp.agent_id = ANY($1::bigint[])
		ORDER BY t.id ASC
	`, agentIDs)
	if err != nil {
		return nil, fmt.Errorf("list agent thread participations: %w", err)
	}
	defer rows.Close()

	var out []sessionports.AgentThreadParticipationRow
	for rows.Next() {
		var (
			row   sessionports.AgentThreadParticipationRow
			keyID *string
		)
		if err := rows.Scan(&row.AgentID, &row.ThreadID, &row.Subject, &keyID, &row.State, &row.SessionID); err != nil {
			return nil, fmt.Errorf("scan agent thread participation: %w", err)
		}
		if row.Subject, err = r.crypto.readThreadText(row.ThreadID, "subject", keyID, row.Subject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent thread participations: %w", err)
	}
	return out, nil
}

// ListUISessionLastMessages returns the latest non-deleted message timestamp per session.
func (r *SessionRepo) ListUISessionLastMessages(ctx context.Context, sessionIDs []int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT author_session, MAX(created_at)
		FROM messages
		WHERE author_session = ANY($1::bigint[]) AND deleted_at IS NULL
		GROUP BY author_session
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list session last messages: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sid int64
		var ts time.Time
		if err := rows.Scan(&sid, &ts); err != nil {
			return nil, fmt.Errorf("scan session last message: %w", err)
		}
		out[sid] = ts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session last messages: %w", err)
	}
	return out, nil
}

// ListUISessionActions returns unfinished actions targeting sessionIDs ordered
// newest first, plus any spawn actions targeting legacySpawnSessionIDs (for
// legacy sessions where sessions.spawn_action_id is NULL).
func (r *SessionRepo) ListUISessionActions(ctx context.Context, sessionIDs, legacySpawnSessionIDs []int64) ([]sessionports.SessionOpenActionRow, error) {
	if len(sessionIDs) == 0 && len(legacySpawnSessionIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	query := `
		SELECT a.target_session_id, a.id, a.type, a.state, a.parameters, a.content_key_id, ` + actionOwnerUserIDSQL("a") + `, a.requested_at, (a.finished_at IS NOT NULL) AS is_finished
		FROM actions a
		WHERE a.target_session_id = ANY($1::bigint[])
		  AND a.finished_at IS NULL
		ORDER BY a.id DESC
	`
	args := []any{sessionIDs}
	if len(legacySpawnSessionIDs) > 0 {
		query = `
			SELECT a.target_session_id, a.id, a.type, a.state, a.parameters, a.content_key_id, ` + actionOwnerUserIDSQL("a") + `, a.requested_at, (a.finished_at IS NOT NULL) AS is_finished
			FROM actions a
			WHERE (a.target_session_id = ANY($1::bigint[]) AND a.finished_at IS NULL)
			   OR (a.target_session_id = ANY($2::bigint[]) AND a.type = $3)
			ORDER BY a.id DESC
		`
		args = append(args, legacySpawnSessionIDs, domain.ActionTypeSessionSpawn)
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list ui session actions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.SessionOpenActionRow
	for rows.Next() {
		var (
			row         sessionports.SessionOpenActionRow
			keyID       *string
			ownerUserID int64
		)
		if err := rows.Scan(&row.TargetSessionID, &row.ID, &row.Type, &row.State, &row.Parameters, &keyID, &ownerUserID, &row.RequestedAt, &row.IsFinished); err != nil {
			return nil, fmt.Errorf("scan ui session action: %w", err)
		}
		if row.Parameters, err = r.crypto.openActionJSON(ownerUserID, "parameters", keyID, row.Parameters); err != nil {
			return nil, fmt.Errorf("open ui session action %d parameters: %w", row.ID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ui session actions: %w", err)
	}
	return out, nil
}

// ListSessionTakeoverSources returns the whole handoff chain behind sessionIDs.
func (r *SessionRepo) ListSessionTakeoverSources(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.SessionTakeover, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return listTakeoverChains(ctx, QuerierFromContext(ctx, r.pool), userID,
		`SELECT unnest($2::bigint[])`, sessionIDs)
}

func (r *SessionRepo) ListSessionTakeoversByCode(ctx context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	return listTakeoverChains(ctx, QuerierFromContext(ctx, r.pool), userID,
		`SELECT id FROM sessions WHERE code = ANY($2::text[])`, codes)
}

// ListUIInstallations returns installation capabilities and linked accounts
// for machineIDs in deterministic ID order.
func (r *SessionRepo) ListUIInstallations(ctx context.Context, machineIDs []int64) ([]sessionports.UIInstallationRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT i.id, i.machine_id, LOWER(i.tool), i.capabilities, i.parallel_accounts,
		       `+installationPrimaryAccountIDSQL+`,
		       `+installationAccountLinksSQL+`
		FROM installations i
		WHERE i.machine_id = ANY($1::bigint[])
		ORDER BY i.id ASC
	`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list ui installations: %w", err)
	}
	defer rows.Close()

	var out []sessionports.UIInstallationRow
	for rows.Next() {
		var (
			row   sessionports.UIInstallationRow
			links []byte
		)
		if err := rows.Scan(&row.ID, &row.MachineID, &row.Tool, &row.Capabilities, &row.ParallelAccounts, &row.ToolAccountID, &links); err != nil {
			return nil, fmt.Errorf("scan ui installation: %w", err)
		}
		if row.Accounts, err = decodeInstallationAccountLinks(links); err != nil {
			return nil, fmt.Errorf("decode accounts of ui installation %d: %w", row.ID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ui installations: %w", err)
	}
	return out, nil
}

// uiSessionsListQuery builds the query text of ListUISessions. What exists is
// listed: a sleeping session keeps its place whatever the ended window is
// (#1020).
func uiSessionsListQuery() string {
	return `
		SELECT s.id, s.agent_id, m.id, s.installation_id,
		       s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(a.repo, ''),
		       s.code, COALESCE(s.role, ''), a.name,
		       a.name || '@' || m.name, m.name, a.agent_type, COALESCE(NULLIF(s.adapter, ''), a.agent_type),
		       COALESCE(NULLIF(a.repo, ''), 'aucun'),
		       COALESCE(s.cwd, ''),
		       s.started_at, s.ended_at, s.end_reason, s.last_seen_at,
		       s.model, s.reasoning, s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, ''),
		       CASE WHEN LOWER(COALESCE(ta.type, '')) = 'local' THEN 'local'
		            ELSE COALESCE(NULLIF(ta.billing_tier_override, ''), NULLIF(ta.billing_tier, ''), '') END,
		       s.delivery_blocked,
		       sd.deliverer, sd.heartbeat_at,
		       s.capabilities,
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
		       sm.tokens_input, sm.tokens_output, sm.tokens_cache_read, sm.tokens_cache_write, sm.tokens_cache_write_5m, sm.tokens_cache_write_1h, sm.tokens_request_count,
		       h.id, h.state, h.handoff_note, h.trigger_kind, h.reason, h.content_key_id, COALESCE(h.resolved_owner_user_id, 0),
		       s.spawn_action_id, COALESCE(sa.type, ''), sa.parameters, sa.content_key_id,
		       CASE WHEN sa.id IS NOT NULL THEN ` + actionOwnerUserIDSQL("sa") + ` ELSE 0 END,
		       s.secret_hash IS NOT NULL
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		LEFT JOIN LATERAL (
			SELECT ho.id, ho.state, ho.handoff_note, ho.trigger_kind, ho.reason, ho.content_key_id,
			       ` + handoffOwnerUserIDSQL("ho") + ` AS resolved_owner_user_id
			FROM handoffs ho
			WHERE ho.session_id = s.id AND ho.state IN ('handoff_note', 'launch', 'hibernated')
			ORDER BY ho.id DESC
			LIMIT 1
		) h ON TRUE
		WHERE m.owner_user_id = $1
		  AND (s.ended_at IS NULL OR s.ended_at >= now() - interval '7 days' OR h.state = 'hibernated')
		ORDER BY (s.ended_at IS NOT NULL) ASC, s.id ASC
	`
}
