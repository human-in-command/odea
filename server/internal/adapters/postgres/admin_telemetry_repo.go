package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

var _ authports.AdminTelemetry = (*AuthRepo)(nil)
var _ authports.AgentFeedback = (*AuthRepo)(nil)
var _ authports.AdminConsole = (*AuthRepo)(nil)

type feedbackRowScanner interface {
	Scan(dest ...any) error
}

func (r *AuthRepo) scanAgentFeedbackRow(s feedbackRowScanner) (authports.AgentFeedbackRow, error) {
	var (
		row         authports.AgentFeedbackRow
		keyID       *string
		ownerUserID int64
	)
	err := s.Scan(
		&row.ID, &row.OwnerUserID, &row.SessionID, &row.ActorHandle,
		&row.Category, &row.Title, &row.Detail, &row.Command,
		&row.ThreadID, &row.Status, &row.TriageNote, &row.CreatedAt, &row.UpdatedAt,
		&keyID, &ownerUserID,
	)
	if err != nil {
		return row, err
	}
	row.Title, row.Detail, row.TriageNote, err = r.crypto.openAgentFeedbackFields(ownerUserID, row.ThreadID, keyID, row.Title, row.Detail, row.TriageNote)
	return row, err
}

func (r *AuthRepo) CreateAgentFeedback(ctx context.Context, p authports.CreateAgentFeedbackParams) (authports.AgentFeedbackRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var sealed sealedAgentFeedbackFields
	if r.crypto.mode == domain.ContentEncryptionOn {
		ownerUserID, err := resolveFeedbackOwnerUserID(ctx, q, p.OwnerUserID, p.SessionID)
		if err != nil {
			return authports.AgentFeedbackRow{}, fmt.Errorf("insert agent_feedback: %w", err)
		}
		sealed, err = r.crypto.sealAgentFeedbackFields(nil, ownerUserID, p.ThreadID, p.Title, p.Detail, "")
		if err != nil {
			return authports.AgentFeedbackRow{}, fmt.Errorf("insert agent_feedback: %w", err)
		}
	} else {
		sealed = sealedAgentFeedbackFields{title: p.Title, detail: p.Detail}
	}
	row, err := r.scanAgentFeedbackRow(q.QueryRow(ctx, `
		INSERT INTO agent_feedback (
			owner_user_id, session_id, actor_handle, category, title, detail, command, thread_id, triage_note, content_key_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, owner_user_id, session_id, actor_handle, category, title, detail, command,
		          thread_id, status, triage_note, created_at, updated_at, content_key_id, `+feedbackOwnerUserIDSQL("")+`
	`, p.OwnerUserID, p.SessionID, p.ActorHandle, p.Category, sealed.title, sealed.detail, p.Command, p.ThreadID, sealed.triageNote, sealed.keyID))
	if err != nil {
		return authports.AgentFeedbackRow{}, fmt.Errorf("insert agent_feedback: %w", err)
	}
	return row, nil
}

func (r *AuthRepo) ListAgentFeedback(ctx context.Context, statusFilter string, limit int) ([]authports.AgentFeedbackRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		rows pgx.Rows
		err  error
	)
	if statusFilter != "" {
		rows, err = q.Query(ctx, `
			SELECT af.id, af.owner_user_id, af.session_id, af.actor_handle, af.category, af.title, af.detail, af.command,
			       af.thread_id, af.status, af.triage_note, af.created_at, af.updated_at, af.content_key_id, `+feedbackOwnerUserIDSQL("af")+`
			FROM agent_feedback af
			WHERE af.status = $1
			ORDER BY af.created_at DESC, af.id DESC
			LIMIT $2
		`, statusFilter, limit)
	} else {
		rows, err = q.Query(ctx, `
			SELECT af.id, af.owner_user_id, af.session_id, af.actor_handle, af.category, af.title, af.detail, af.command,
			       af.thread_id, af.status, af.triage_note, af.created_at, af.updated_at, af.content_key_id, `+feedbackOwnerUserIDSQL("af")+`
			FROM agent_feedback af
			ORDER BY af.created_at DESC, af.id DESC
			LIMIT $1
		`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list agent_feedback: %w", err)
	}
	defer rows.Close()

	items := make([]authports.AgentFeedbackRow, 0)
	for rows.Next() {
		item, scanErr := r.scanAgentFeedbackRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan agent_feedback: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent_feedback: %w", err)
	}
	return items, nil
}

func (r *AuthRepo) UpdateAgentFeedback(ctx context.Context, id int64, status, triageNote *string) (authports.AgentFeedbackRow, error) {
	var updated authports.AgentFeedbackRow
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var (
			title       string
			detail      string
			curTriage   string
			threadID    *int64
			keyID       *string
			ownerUserID int64
		)
		if err := q.QueryRow(txCtx, `
			SELECT af.title, af.detail, af.triage_note, af.thread_id, af.content_key_id, `+feedbackOwnerUserIDSQL("af")+`
			FROM agent_feedback af
			WHERE af.id = $1
			FOR UPDATE OF af
		`, id).Scan(&title, &detail, &curTriage, &threadID, &keyID, &ownerUserID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("lock agent_feedback %d: %w", id, err)
		}
		var err error
		title, detail, curTriage, err = r.crypto.openAgentFeedbackFields(ownerUserID, threadID, keyID, title, detail, curTriage)
		if err != nil {
			return err
		}
		nextTriage := curTriage
		if triageNote != nil {
			nextTriage = *triageNote
		}
		sealed, err := r.crypto.sealAgentFeedbackFields(keyID, ownerUserID, threadID, title, detail, nextTriage)
		if err != nil {
			return err
		}
		updated, err = r.scanAgentFeedbackRow(q.QueryRow(txCtx, `
			UPDATE agent_feedback
			SET status = COALESCE($2, status),
			    title = $3,
			    detail = $4,
			    triage_note = $5,
			    content_key_id = $6,
			    updated_at = NOW()
			WHERE id = $1
			RETURNING id, owner_user_id, session_id, actor_handle, category, title, detail, command,
			          thread_id, status, triage_note, created_at, updated_at, content_key_id, `+feedbackOwnerUserIDSQL("")+`
		`, id, status, sealed.title, sealed.detail, sealed.triageNote, sealed.keyID))
		if err != nil {
			return fmt.Errorf("update agent_feedback: %w", err)
		}
		return nil
	})
	if err != nil {
		return authports.AgentFeedbackRow{}, err
	}
	return updated, nil
}

func (r *AuthRepo) GetHandoffsTelemetry(ctx context.Context, recentLimit int) (authports.AdminHandoffsTelemetryRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := authports.AdminHandoffsTelemetryRow{
		Recent: make([]authports.AdminHandoffRecentRow, 0),
	}
	err := q.QueryRow(ctx, `
		SELECT
			COUNT(*)::bigint,
			COUNT(*) FILTER (WHERE state = 'done')::bigint,
			COUNT(*) FILTER (WHERE state = 'abandoned')::bigint,
			COUNT(*) FILTER (WHERE state IN ('handoff_note', 'launch'))::bigint,
			COALESCE(
				AVG(EXTRACT(EPOCH FROM (done_at - requested_at)))
				FILTER (WHERE state = 'done' AND done_at IS NOT NULL),
				0
			)::double precision
		FROM handoffs
	`).Scan(&out.Total, &out.Done, &out.Abandoned, &out.Pending, &out.AvgCompletionS)
	if err != nil {
		return out, fmt.Errorf("query handoffs summary: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT h.id, h.session_id, h.agent_id, h.state, h.requester_kind, h.requester_handle,
		       COALESCE(h.end_mode, ''), h.reason, h.content_key_id, `+handoffOwnerUserIDSQL("h")+`,
		       h.requested_at, h.deposited_at, h.done_at, h.successor_session_id
		FROM handoffs h
		ORDER BY h.requested_at DESC, h.id DESC
		LIMIT $1
	`, recentLimit)
	if err != nil {
		return out, fmt.Errorf("query recent handoffs: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			row         authports.AdminHandoffRecentRow
			reason      *string
			keyID       *string
			ownerUserID int64
		)
		if scanErr := rows.Scan(
			&row.ID, &row.SessionID, &row.AgentID, &row.State, &row.RequesterKind, &row.RequesterHandle,
			&row.EndMode, &reason, &keyID, &ownerUserID, &row.RequestedAt, &row.DepositedAt, &row.DoneAt, &row.SuccessorSessionID,
		); scanErr != nil {
			return out, fmt.Errorf("scan recent handoff: %w", scanErr)
		}
		if reason, err = r.crypto.openHandoffOptText(ownerUserID, "reason", keyID, reason); err != nil {
			return out, fmt.Errorf("open recent handoff %d reason: %w", row.ID, err)
		}
		if reason != nil {
			row.Reason = *reason
		}
		out.Recent = append(out.Recent, row)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate recent handoffs: %w", err)
	}
	return out, nil
}

func (r *AuthRepo) GetArbitrationTelemetry(ctx context.Context, recentLimit int) (authports.AdminArbitrationTelemetryRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := authports.AdminArbitrationTelemetryRow{
		ByKind: make([]authports.AdminArbitrationCountRow, 0),
		ByTool: make([]authports.AdminArbitrationCountRow, 0),
		Recent: make([]authports.AdminArbitrationRecentRow, 0),
	}
	if err := q.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM arbitration_audit_log`).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("query arbitration total: %w", err)
	}
	var err error
	if out.ByKind, err = r.listArbitrationByKind(ctx, q); err != nil {
		return out, err
	}
	if out.ByTool, err = r.listArbitrationByTool(ctx, q); err != nil {
		return out, err
	}
	if out.Recent, err = r.listRecentArbitrations(ctx, q, recentLimit); err != nil {
		return out, err
	}
	return out, nil
}

func (r *AuthRepo) listArbitrationByKind(ctx context.Context, q Querier) ([]authports.AdminArbitrationCountRow, error) {
	rows, err := q.Query(ctx, `
		SELECT kind, COUNT(*)::bigint
		FROM arbitration_audit_log
		GROUP BY kind
		ORDER BY COUNT(*) DESC, kind ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query arbitration by kind: %w", err)
	}
	defer rows.Close()

	out := make([]authports.AdminArbitrationCountRow, 0)
	for rows.Next() {
		var item authports.AdminArbitrationCountRow
		if scanErr := rows.Scan(&item.Key, &item.Count); scanErr != nil {
			return nil, fmt.Errorf("scan arbitration by kind: %w", scanErr)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate arbitration by kind: %w", err)
	}
	return out, nil
}

func (r *AuthRepo) listArbitrationByTool(ctx context.Context, q Querier) ([]authports.AdminArbitrationCountRow, error) {
	rows, err := q.Query(ctx, `
		SELECT COALESCE(chosen_tool, ''), COUNT(*)::bigint
		FROM arbitration_audit_log
		GROUP BY COALESCE(chosen_tool, '')
		ORDER BY COUNT(*) DESC, COALESCE(chosen_tool, '') ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query arbitration by tool: %w", err)
	}
	defer rows.Close()

	out := make([]authports.AdminArbitrationCountRow, 0)
	for rows.Next() {
		var item authports.AdminArbitrationCountRow
		if scanErr := rows.Scan(&item.Key, &item.Count); scanErr != nil {
			return nil, fmt.Errorf("scan arbitration by tool: %w", scanErr)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate arbitration by tool: %w", err)
	}
	return out, nil
}

func (r *AuthRepo) listRecentArbitrations(ctx context.Context, q Querier, recentLimit int) ([]authports.AdminArbitrationRecentRow, error) {
	rows, err := q.Query(ctx, `
		SELECT id, owner_user_id, kind, COALESCE(requested_level, ''), COALESCE(chosen_tool, ''),
		       COALESCE(chosen_model, ''), COALESCE(account_provider, ''), COALESCE(reason, ''),
		       quota_snapshot, created_at
		FROM arbitration_audit_log
		ORDER BY created_at DESC, id DESC
		LIMIT $1
	`, recentLimit)
	if err != nil {
		return nil, fmt.Errorf("query recent arbitrations: %w", err)
	}
	defer rows.Close()

	out := make([]authports.AdminArbitrationRecentRow, 0)
	for rows.Next() {
		var item authports.AdminArbitrationRecentRow
		if scanErr := rows.Scan(
			&item.ID, &item.OwnerUserID, &item.Kind, &item.RequestedLevel, &item.ChosenTool,
			&item.ChosenModel, &item.AccountProvider, &item.Reason, &item.RawQuota, &item.CreatedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("scan recent arbitration: %w", scanErr)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent arbitrations: %w", err)
	}
	return out, nil
}

func (r *AuthRepo) GetFeedbackTelemetry(ctx context.Context, recentLimit int) (authports.AdminFeedbackTelemetryRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := authports.AdminFeedbackTelemetryRow{
		Recent: make([]authports.AgentFeedbackRow, 0),
	}
	if err := q.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'open')::bigint,
			COUNT(*)::bigint
		FROM agent_feedback
	`).Scan(&out.OpenCount, &out.TotalCount); err != nil {
		return out, fmt.Errorf("query feedback telemetry counts: %w", err)
	}

	rows, err := q.Query(ctx, `
		SELECT af.id, af.owner_user_id, af.session_id, af.actor_handle, af.category, af.title, af.detail, af.command,
		       af.thread_id, af.status, af.triage_note, af.created_at, af.updated_at, af.content_key_id, `+feedbackOwnerUserIDSQL("af")+`
		FROM agent_feedback af
		ORDER BY af.created_at DESC, af.id DESC
		LIMIT $1
	`, recentLimit)
	if err != nil {
		return out, fmt.Errorf("query recent feedback: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		item, scanErr := r.scanAgentFeedbackRow(rows)
		if scanErr != nil {
			return out, fmt.Errorf("scan recent feedback: %w", scanErr)
		}
		out.Recent = append(out.Recent, item)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate recent feedback: %w", err)
	}
	return out, nil
}

func (r *AuthRepo) GetTechnicalDBTelemetry(ctx context.Context) (bool, int64) {
	if r.pool == nil {
		return false, 0
	}
	if err := r.pool.Ping(ctx); err != nil {
		return false, 0
	}
	q := QuerierFromContext(ctx, r.pool)
	var incidents24h int64
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*)::bigint
		FROM connector_incidents
		WHERE created_at >= NOW() - INTERVAL '24 hours'
	`).Scan(&incidents24h); err != nil {
		slog.WarnContext(ctx, "read connector incidents telemetry", slog.String("error", err.Error()))
	}
	return true, incidents24h
}

func (r *AuthRepo) GetAdminConsoleSystemStats(ctx context.Context, now time.Time) authports.AdminConsoleSystemStatsRow {
	var stats authports.AdminConsoleSystemStatsRow
	if r.pool == nil {
		return stats
	}
	if err := r.pool.Ping(ctx); err == nil {
		stats.DBOK = true
	}
	q := QuerierFromContext(ctx, r.pool)
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE ended_at IS NULL`).Scan(&stats.ActiveSessions); err != nil {
		slog.WarnContext(ctx, "read active sessions stat", slog.String("error", err.Error()))
	}
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM machines WHERE retired_at IS NULL`).Scan(&stats.ActiveMachines); err != nil {
		slog.WarnContext(ctx, "read active machines stat", slog.String("error", err.Error()))
	}
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM enrollments WHERE state = 'pending' AND expires_at > $1`, now).Scan(&stats.PendingEnrollments); err != nil {
		slog.WarnContext(ctx, "read pending enrollments stat", slog.String("error", err.Error()))
	}
	return stats
}

func (r *AuthRepo) ListAdminConsoleUsers(ctx context.Context) ([]authports.AdminConsoleUserRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT u.id, u.login, u.display_name, u.platform_admin, u.kind, u.state, u.created_at,
		       COUNT(DISTINCT m.id) FILTER (
		           WHERE m.retired_at IS NULL
		       ) AS machine_count,
		       COUNT(s.id) FILTER (
		           WHERE s.ended_at IS NULL
		       ) AS session_count
		FROM users u
		LEFT JOIN machines m ON m.owner_user_id = u.id
		LEFT JOIN agents a ON a.machine_id = m.id
		LEFT JOIN sessions s ON s.agent_id = a.id
		GROUP BY u.id
		ORDER BY u.created_at ASC, u.id ASC
		LIMIT 500
	`)
	if err != nil {
		return nil, fmt.Errorf("list admin console users: %w", err)
	}
	defer rows.Close()

	users := make([]authports.AdminConsoleUserRow, 0)
	for rows.Next() {
		var u authports.AdminConsoleUserRow
		if scanErr := rows.Scan(
			&u.ID, &u.Login, &u.DisplayName, &u.PlatformAdmin, &u.Kind, &u.State, &u.CreatedAt,
			&u.MachineCount, &u.SessionCount,
		); scanErr != nil {
			return nil, fmt.Errorf("scan admin console user: %w", scanErr)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin console users: %w", err)
	}
	return users, nil
}

func (r *AuthRepo) ListAdminConsoleOrganizations(ctx context.Context) ([]authports.AdminConsoleOrgRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT o.id, o.name,
		       (SELECT COUNT(*) FROM memberships ms WHERE ms.organization_id = o.id) AS member_count,
		       (SELECT COUNT(*) FROM teams t WHERE t.organization_id = o.id) AS team_count
		FROM organizations o
		ORDER BY o.created_at ASC, o.id ASC
		LIMIT 200
	`)
	if err != nil {
		return nil, fmt.Errorf("list admin console organizations: %w", err)
	}
	defer rows.Close()

	orgs := make([]authports.AdminConsoleOrgRow, 0)
	for rows.Next() {
		var org authports.AdminConsoleOrgRow
		if scanErr := rows.Scan(&org.ID, &org.Name, &org.MemberCount, &org.TeamCount); scanErr != nil {
			return nil, fmt.Errorf("scan admin console organization: %w", scanErr)
		}
		orgs = append(orgs, org)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin console organizations: %w", err)
	}
	return orgs, nil
}

func (r *AuthRepo) ListAdminConsoleMachines(ctx context.Context, pulseCutoff time.Time) ([]authports.AdminConsoleMachineRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT m.name, COALESCE(u.login, ''), COALESCE(u.display_name, ''),
		       m.retired_at IS NOT NULL AS retired,
		       EXISTS (
		           SELECT 1
		           FROM sessions s
		           JOIN agents a ON a.id = s.agent_id
		           WHERE a.machine_id = m.id
		             AND s.ended_at IS NULL
		             AND s.last_seen_at >= $1
		       ) AS online,
		       (SELECT MAX(s.last_seen_at)
		        FROM sessions s
		        JOIN agents a ON a.id = s.agent_id
		        WHERE a.machine_id = m.id) AS last_seen_at
		FROM machines m
		JOIN users u ON u.id = m.owner_user_id
		ORDER BY m.retired_at IS NOT NULL ASC, u.login ASC, m.name ASC
		LIMIT 500
	`, pulseCutoff)
	if err != nil {
		return nil, fmt.Errorf("list admin console machines: %w", err)
	}
	defer rows.Close()

	machines := make([]authports.AdminConsoleMachineRow, 0)
	for rows.Next() {
		var m authports.AdminConsoleMachineRow
		if scanErr := rows.Scan(
			&m.Name, &m.OwnerLogin, &m.OwnerName, &m.Retired, &m.Online, &m.LastSeenAt,
		); scanErr != nil {
			return nil, fmt.Errorf("scan admin console machine: %w", scanErr)
		}
		machines = append(machines, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin console machines: %w", err)
	}
	return machines, nil
}
