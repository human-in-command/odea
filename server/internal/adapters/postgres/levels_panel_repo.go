package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

var _ orchestrationports.LevelsPanelRepository = (*OrchestrationRepo)(nil)

// maxQuotaHistoryRows bounds one read of quota_history, newest measures first.
const maxQuotaHistoryRows = 20000

// ListQuotaHistorySince returns the quota measures taken since a moment, oldest first.
func (r *OrchestrationRepo) ListQuotaHistorySince(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.QuotaWindow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tool_account_id, scope, window_name, utilization, resets_at, measured_at
		FROM (
			SELECT id, tool_account_id, scope, window_name, utilization, resets_at, measured_at
			FROM quota_history
			WHERE owner_user_id = $1 AND measured_at >= $2
			ORDER BY measured_at DESC, id DESC
			LIMIT $3
		) recent
		ORDER BY measured_at ASC, id ASC
	`, ownerUserID, since, maxQuotaHistoryRows)
	if err != nil {
		return nil, fmt.Errorf("list quota history for owner %d: %w", ownerUserID, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.QuotaWindow, error) {
		var w domain.QuotaWindow
		err := row.Scan(&w.ToolAccountID, &w.Scope, &w.WindowName, &w.Utilization, &w.ResetsAt, &w.MeasuredAt)
		return w, err
	})
}

// providerLastLaunchesSQL reads, per (provider, account, model), the date of
// the last real launch of an owner ($1) over done spawn actions ($2). A handoff
// is told by its row in handoffs (indexed on action_id), not by actions.parameters (#1435, #2740).
// Shared with loadOwnerModelSelectionDataSQL.
const providerLastLaunchesSQL = `
	SELECT COALESCE(NULLIF(lower(ta.provider), ''), ''),
	       COALESCE(ta.id, 0),
	       COALESCE(s.model, ''),
	       MAX(COALESCE(a.finished_at, a.requested_at))
	FROM actions a
	JOIN installations i ON i.id = a.target_installation_id
	LEFT JOIN machines m ON m.id = i.machine_id
	LEFT JOIN tool_accounts ta ON ta.id = COALESCE(a.target_tool_account_id, ` + installationPrimaryAccountIDSQL + `)
	LEFT JOIN sessions s ON s.spawn_action_id = a.id
	WHERE a.type = $2
	  AND a.state = 'done'
	  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.action_id = a.id)
	  AND (
	      (m.owner_user_id = $1 AND m.retired_at IS NULL)
	      OR ta.owner_user_id = $1
	  )
	GROUP BY 1, 2, 3
	ORDER BY 1, 2, 3
`

// ListProviderLastLaunches returns, per subscription and model, the date of the
// last real launch on the owner's machines and tool accounts (#2740).
func (r *OrchestrationRepo) ListProviderLastLaunches(ctx context.Context, ownerUserID int64) ([]domain.ProviderLastLaunch, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, providerLastLaunchesSQL, ownerUserID, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list provider last launches for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	var out []domain.ProviderLastLaunch
	for rows.Next() {
		var l domain.ProviderLastLaunch
		if err := rows.Scan(&l.Provider, &l.AccountID, &l.Model, &l.At); err != nil {
			return nil, fmt.Errorf("scan provider last launch for owner %d: %w", ownerUserID, err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListRecentLaunches returns the latest sessions really started on the owner's
// machines, newest first, handoffs excluded. What the launch did not set (the
// model or effort of a tool's default) is read on the session.
//
// The parameters hold the whole brief of a launch, so they are read on the
// latest ones only, and once each.
func (r *OrchestrationRepo) ListRecentLaunches(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelLaunch, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH latest AS MATERIALIZED (
			SELECT a.id, COALESCE(a.finished_at, a.requested_at) AS at,
			       a.origin_thread_id, a.parameters, a.content_key_id, a.result_session_id
			FROM actions a
			JOIN installations i ON i.id = a.target_installation_id
			JOIN machines m ON m.id = i.machine_id
			WHERE m.owner_user_id = $1
			  AND a.type = $2
			  AND a.state = 'done'
			ORDER BY a.id DESC
			LIMIT 4 * $3::int
		)
		SELECT l.id, l.at,
		       COALESCE(s.role, ''), s.code,
		       COALESCE(s.model, ''), COALESCE(s.reasoning, ''),
		       l.parameters, l.content_key_id,
		       l.origin_thread_id, s.id
		FROM latest l
		JOIN sessions s ON s.id = l.result_session_id
		ORDER BY l.id DESC
	`, ownerUserID, domain.ActionTypeSessionSpawn, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent launches for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	out := make([]domain.LevelsPanelLaunch, 0, limit)
	for rows.Next() {
		var (
			l                        domain.LevelsPanelLaunch
			sessRole, sessCode       string
			sessModel, sessReasoning string
			rawParams                []byte
			keyID                    *string
		)
		if err := rows.Scan(&l.ActionID, &l.At, &sessRole, &sessCode, &sessModel, &sessReasoning,
			&rawParams, &keyID, &l.ThreadID, &l.SessionID); err != nil {
			return nil, err
		}
		plainParams, err := r.crypto.openActionJSON(ownerUserID, "parameters", keyID, rawParams)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Role          string          `json:"role"`
			Level         string          `json:"level"`
			Model         string          `json:"model"`
			Reasoning     string          `json:"reasoning"`
			LevelFallback json.RawMessage `json:"level_fallback"`
			HandoffID     json.RawMessage `json:"handoff_id"`
		}
		if len(plainParams) > 0 {
			_ = json.Unmarshal(plainParams, &parsed)
		}
		if isNonZeroJSONValue(parsed.HandoffID) {
			continue
		}
		l.Name = firstNonEmpty(sessRole, parsed.Role, sessCode)
		l.Level = parsed.Level
		l.RequestedLevel = parsed.Level
		l.Model = firstNonEmpty(parsed.Model, sessModel)
		l.Effort = firstNonEmpty(parsed.Reasoning, sessReasoning)
		trimmedFallback := bytes.TrimSpace(parsed.LevelFallback)
		l.Fallback = len(trimmedFallback) > 0 && trimmedFallback[0] == '{'
		out = append(out, l)
		if len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

func isNonZeroJSONValue(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null" && trimmed != "0" && trimmed != `""` && trimmed != `"0"`
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ListRecentHandoffs returns the latest completed handoffs between the owner's
// sessions, newest first.
func (r *OrchestrationRepo) ListRecentHandoffs(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelHandoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT h.id, COALESCE(h.done_at, h.requested_at),
		       COALESCE(NULLIF(succ.role, ''), NULLIF(pred.role, ''), succ.code),
		       h.trigger_kind,
		       COALESCE(pred.model, ''), COALESCE(pred.reasoning, ''),
		       COALESCE(NULLIF(h.parameters->>'model', ''), succ.model, ''),
		       COALESCE(NULLIF(h.parameters->>'reasoning', ''), succ.reasoning, ''),
		       t.id, succ.id
		FROM handoffs h
		JOIN sessions pred ON pred.id = h.session_id
		JOIN sessions succ ON succ.id = h.successor_session_id
		JOIN agents ag ON ag.id = succ.agent_id
		JOIN machines m ON m.id = ag.machine_id
		LEFT JOIN LATERAL (
			SELECT th.id
			FROM thread_participants tp
			JOIN threads th ON th.id = tp.thread_id
			WHERE tp.session_id = succ.id AND th.state = 'open'
			ORDER BY th.last_activity_at DESC, th.id DESC
			LIMIT 1
		) t ON TRUE
		WHERE m.owner_user_id = $1 AND h.state = 'done'
		ORDER BY COALESCE(h.done_at, h.requested_at) DESC, h.id DESC
		LIMIT $2
	`, ownerUserID, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent handoffs for owner %d: %w", ownerUserID, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.LevelsPanelHandoff, error) {
		var h domain.LevelsPanelHandoff
		err := row.Scan(&h.HandoffID, &h.At, &h.Name, &h.Trigger, &h.FromModel, &h.FromEffort,
			&h.ToModel, &h.ToEffort, &h.ThreadID, &h.SessionID)
		return h, err
	})
}

// ListOpenSessionModels returns the owner's open sessions with what each runs.
func (r *OrchestrationRepo) ListOpenSessionModels(ctx context.Context, ownerUserID int64) ([]domain.LevelsPanelSession, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, s.code, COALESCE(s.role, ''), a.agent_type,
		       COALESCE(s.model, ''), COALESCE(s.reasoning, ''),
		       act.parameters, act.content_key_id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN actions act ON act.id = s.spawn_action_id
		WHERE m.owner_user_id = $1 AND s.ended_at IS NULL
		ORDER BY s.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list open session models for owner %d: %w", ownerUserID, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.LevelsPanelSession, error) {
		var (
			s      domain.LevelsPanelSession
			params []byte
			keyID  *string
		)
		if err := row.Scan(&s.ID, &s.Code, &s.Name, &s.Tool, &s.Model, &s.Effort, &params, &keyID); err != nil {
			return s, err
		}
		plainParams, err := r.crypto.openActionJSON(ownerUserID, "parameters", keyID, params)
		if err != nil {
			return s, err
		}
		s.RequestedLevel = domain.ParseActionLaunchLevel(plainParams)
		return s, nil
	})
}

// ListHiddenNewerModels returns the newer-model offers the owner turned down (#1742).
func (r *OrchestrationRepo) ListHiddenNewerModels(ctx context.Context, ownerUserID int64) ([]domain.HiddenNewerModel, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tool, provider, level_rank, model_id
		FROM user_hidden_newer_models
		WHERE owner_user_id = $1
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list hidden newer models for owner %d: %w", ownerUserID, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.HiddenNewerModel, error) {
		var h domain.HiddenNewerModel
		err := row.Scan(&h.Tool, &h.Provider, &h.Rank, &h.Model)
		return h, err
	})
}

// HideNewerModel records that the owner keeps the current model over this one.
func (r *OrchestrationRepo) HideNewerModel(ctx context.Context, ownerUserID int64, hidden domain.HiddenNewerModel, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO user_hidden_newer_models (owner_user_id, tool, provider, level_rank, model_id, hidden_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (owner_user_id, tool, provider, level_rank, model_id) DO NOTHING
	`, ownerUserID, hidden.Tool, hidden.Provider, hidden.Rank, hidden.Model, now.UTC()); err != nil {
		return fmt.Errorf("hide newer model %q for owner %d: %w", hidden.Model, ownerUserID, err)
	}
	return nil
}
