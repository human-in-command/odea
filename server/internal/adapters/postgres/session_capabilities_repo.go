package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionCapabilitiesRepository = (*SessionRepo)(nil)

func (r *SessionRepo) GetSessionCapabilitiesRow(ctx context.Context, sessionID int64) (sessionports.SessionCapabilitiesRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var row sessionports.SessionCapabilitiesRow
	err := q.QueryRow(ctx, `
		SELECT s.id, s.code, a.name, a.agent_type,
		       m.id, m.name, m.owner_user_id,
		       s.wake_mode, s.started_at, s.last_seen_at, s.ended_at,
		       s.tool_account_id, s.model, s.reasoning, s.capabilities,
		       sd.deliverer,
		       sm.context_used, sm.context_max,
		       sm.tokens_input, sm.tokens_output, sm.tokens_cache_read, sm.tokens_cache_write,
		       sm.tokens_request_count, sm.tokens_at,
		       sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
		       m.capabilities, inst.capabilities
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN installations inst ON inst.machine_id = m.id AND LOWER(inst.tool) = LOWER(a.agent_type)
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		WHERE s.id = $1
	`, sessionID).Scan(
		&row.SessionID, &row.Code, &row.AgentName, &row.AgentType,
		&row.MachineID, &row.MachineName, &row.OwnerUserID,
		&row.WakeMode, &row.StartedAt, &row.LastSeenAt, &row.EndedAt,
		&row.ToolAccountID, &row.Model, &row.Reasoning, &row.CapabilitiesRaw,
		&row.Deliverer,
		&row.ContextUsed, &row.ContextMax,
		&row.TokensInput, &row.TokensOutput, &row.TokensCacheRead, &row.TokensCacheWrite,
		&row.TokensRequestCount, &row.TokensAt,
		&row.MetricNature, &row.MetricState, &row.MetricReason, &row.MeasuredAt, &row.MeasuredFor,
		&row.MachineCapsRaw, &row.InstallationCapsRaw,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sessionports.SessionCapabilitiesRow{}, domain.ErrNotFound
		}
		return sessionports.SessionCapabilitiesRow{}, fmt.Errorf("query session capabilities %d: %w", sessionID, err)
	}
	return row, nil
}

func (r *SessionRepo) ResolveSessionToolAccount(
	ctx context.Context,
	toolAccountID *int64,
	ownerUserID int64,
	provider string,
) (sessionports.SessionToolAccountSummary, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out sessionports.SessionToolAccountSummary
	var err error
	if toolAccountID != nil && *toolAccountID > 0 {
		err = q.QueryRow(ctx, `
			SELECT id, provider, label, capabilities FROM tool_accounts WHERE id = $1
		`, *toolAccountID).Scan(&out.ID, &out.Provider, &out.Label, &out.CapabilitiesRaw)
	} else if provider != "" && ownerUserID > 0 {
		err = q.QueryRow(ctx, `
			SELECT id, provider, label, capabilities
			FROM tool_accounts
			WHERE owner_user_id = $1 AND lower(provider) = lower($2)
			ORDER BY id ASC
			LIMIT 1
		`, ownerUserID, provider).Scan(&out.ID, &out.Provider, &out.Label, &out.CapabilitiesRaw)
	} else {
		return sessionports.SessionToolAccountSummary{}, false, nil
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sessionports.SessionToolAccountSummary{}, false, nil
		}
		return sessionports.SessionToolAccountSummary{}, false, fmt.Errorf("resolve session tool account: %w", err)
	}
	return out, out.ID > 0, nil
}

func (r *SessionRepo) ListInstallationDeclaredModelsRaw(ctx context.Context, machineID int64) ([]sessionports.InstallationDeclaredModelsRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT LOWER(i.tool), `+installationDeclaredModelsSQL+`, i.capabilities
		FROM installations i
		WHERE i.machine_id = $1
	`, machineID)
	if err != nil {
		return nil, fmt.Errorf("list installation declared models for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	var out []sessionports.InstallationDeclaredModelsRow
	for rows.Next() {
		var (
			item      sessionports.InstallationDeclaredModelsRow
			accModels []byte
			caps      []byte
		)
		if err := rows.Scan(&item.Tool, &accModels, &caps); err != nil {
			return nil, fmt.Errorf("scan installation declared models for machine %d: %w", machineID, err)
		}
		if item.ModelsRaw = installationDeclaredModelsRaw(accModels, caps); len(item.ModelsRaw) > 0 {
			out = append(out, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installation declared models for machine %d: %w", machineID, err)
	}
	return out, nil
}

func (r *SessionRepo) ListToolAccountQuotas(ctx context.Context, toolAccountID int64) ([]sessionports.SessionQuotaRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT scope, window_name, utilization, resets_at, measured_at
		FROM quotas
		WHERE tool_account_id = $1
		ORDER BY scope ASC, window_name ASC
	`, toolAccountID)
	if err != nil {
		return nil, fmt.Errorf("list quotas for tool account %d: %w", toolAccountID, err)
	}
	defer rows.Close()

	var out []sessionports.SessionQuotaRow
	for rows.Next() {
		var item sessionports.SessionQuotaRow
		if err := rows.Scan(&item.Scope, &item.WindowName, &item.Utilization, &item.ResetsAt, &item.MeasuredAt); err != nil {
			return nil, fmt.Errorf("scan quota for tool account %d: %w", toolAccountID, err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate quotas for tool account %d: %w", toolAccountID, err)
	}
	return out, nil
}

func (r *SessionRepo) ListSessionLaunchedActions(ctx context.Context, sessionID int64) ([]sessionports.SessionLaunchedActionRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT act.id, act.target_session_id, ls.code, ls.role,
		       act.origin_thread_id, t.subject, t.content_key_id, act.requested_at, ls.last_seen_at
		FROM actions act
		LEFT JOIN sessions ls ON ls.id = act.target_session_id
		LEFT JOIN threads t ON t.id = act.origin_thread_id
		WHERE act.requester_session_id = $1
		  AND act.type = $2
		  AND act.state IN ('requested', 'pending', 'in_progress', 'done')
		  AND (ls.id IS NULL OR ls.ended_at IS NULL)
		ORDER BY act.requested_at ASC
	`, sessionID, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list launched actions for session %d: %w", sessionID, err)
	}
	defer rows.Close()

	var out []sessionports.SessionLaunchedActionRow
	for rows.Next() {
		var (
			item        sessionports.SessionLaunchedActionRow
			threadKeyID *string
		)
		if err := rows.Scan(
			&item.ActionID, &item.TargetSessionID, &item.TargetCode, &item.TargetRole,
			&item.ThreadID, &item.ThreadSubject, &threadKeyID, &item.RequestedAt, &item.LastActivityAt,
		); err != nil {
			return nil, fmt.Errorf("scan launched action for session %d: %w", sessionID, err)
		}
		if item.ThreadID != nil && item.ThreadSubject != nil {
			if item.ThreadSubject, err = r.crypto.readOptionalThreadTextPtr(*item.ThreadID, "subject", threadKeyID, item.ThreadSubject); err != nil {
				return nil, fmt.Errorf("open thread %d subject: %w", *item.ThreadID, err)
			}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate launched actions for session %d: %w", sessionID, err)
	}
	return out, nil
}

func (r *SessionRepo) GetSessionSeat(ctx context.Context, targetSessionID int64, actor domain.Actor) (*sessionports.SessionSeatRow, error) {
	if actor.Kind != domain.ActorOperator && actor.Kind != domain.ActorSession {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var (
		row          sessionports.SessionSeatRow
		ownerUserID  int64
		crewName     string
		crewKeyID    *string
		structName   string
		planRaw      string
		versionKeyID *string
	)
	err := q.QueryRow(ctx, `
		SELECT c.id, c.name, c.content_key_id,
		       c.structure_id, v.name, v.plan, v.content_key_id,
		       st.owner_user_id, `+holdsCrewSeatSQL("c.id")+`,
		       h.seat_key
		FROM sessions s
		JOIN session_lineages relay ON relay.id = s.lineage_id AND relay.current_session_id = s.id
		JOIN seat_holds h ON h.lineage_id = s.lineage_id
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE s.id = $1
		  AND s.ended_at IS NULL
		  AND h.ended_at IS NULL AND h.stops_since IS NULL AND h.seat_key IS NOT NULL
		  AND c.removed_at IS NULL
		ORDER BY h.id DESC
		LIMIT 1
	`, targetSessionID, actor.SessionID).Scan(
		&row.CrewID, &crewName, &crewKeyID,
		&row.StructureID, &structName, &planRaw, &versionKeyID,
		&ownerUserID, &row.Audience.HoldsSeat,
		&row.Key,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query seat of session %d: %w", targetSessionID, err)
	}
	row.Audience.OwnerUserID = ownerUserID
	if !row.Audience.Includes(actor) {
		return nil, nil
	}
	if row.CrewName, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), crewKeyID, crewName); err != nil {
		return nil, fmt.Errorf("open crews.name %d: %w", row.CrewID, err)
	}
	if row.StructureName, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), versionKeyID, structName); err != nil {
		return nil, fmt.Errorf("open structure_versions.name for crew %d: %w", row.CrewID, err)
	}
	openedPlan, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), versionKeyID, planRaw)
	if err != nil {
		return nil, fmt.Errorf("open structure_versions.plan for crew %d: %w", row.CrewID, err)
	}
	var plan domain.StructurePlan
	if err := json.Unmarshal([]byte(openedPlan), &plan); err != nil {
		return nil, fmt.Errorf("decode structure_versions.plan for crew %d: %w", row.CrewID, err)
	}
	for _, s := range plan.Seats {
		if string(s.Key) == row.Key {
			row.Name = s.Name
			break
		}
	}
	return &row, nil
}
