package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

type pendingInviteRow struct {
	id             int64
	threadID       int64
	ownerUserID    *int64
	teamID         *int64
	invitedBy      *int64
	invitedByKind  string
	invitedByLabel string
	includeHistory bool
	readsFrom      int64
	createdAt      time.Time
}

func (r *SessionRepo) insertPendingInvitationAcceptedMessage(
	ctx context.Context,
	querier Querier,
	invite pendingInviteRow,
	inviteRef string,
	agentID, sessionID int64,
	now time.Time,
) (int64, error) {
	historyNote := ""
	if !invite.includeHistory {
		historyNote = " (without history)"
	}
	sinceStr := invite.createdAt.UTC().Format("2006-01-02 15:04")
	content := fmt.Sprintf("%s joined: invitation from %s pending since %s%s", inviteRef, invite.invitedByLabel, sinceStr, historyNote)
	acceptedEvent := domain.PendingInviteAcceptedEvent(invite.invitedByKind, invite.invitedByLabel, inviteRef, agentID, sessionID, invite.includeHistory)
	event, evRaw, err := domain.EncodeEventFields(acceptedEvent)
	if err != nil {
		return 0, fmt.Errorf("encode pending invitation accepted message for thread %d: %w", invite.threadID, err)
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, event, evRaw)
	sealedContent, sealedEventData, contentKeyID, err := r.crypto.sealSystemMessage(invite.threadID, content, evRaw, false)
	if err != nil {
		return 0, err
	}
	var sysMsgID int64
	if err := querier.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			caused_by_agent, caused_by_session, content, event, event_data, created_at, silent, content_key_id
		)
		VALUES ($1, $2, $3, 'system', $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`, invite.threadID, invite.ownerUserID, invite.teamID, agentID, sessionID, sealedContent, event, sealedEventData, now, silent, contentKeyID).Scan(&sysMsgID); err != nil {
		return 0, fmt.Errorf("emit pending invitation accepted message for thread %d: %w", invite.threadID, err)
	}
	return sysMsgID, nil
}

var _ sessionports.SessionSupportRepository = (*SessionRepo)(nil)
var _ sessionports.SessionCandidatesRepository = (*SessionRepo)(nil)

// ListGuestMessageMeta returns authorship and event metadata for the given message IDs.
func (r *SessionRepo) ListGuestMessageMeta(ctx context.Context, messageIDs []int64) ([]sessionports.GuestMessageMetaRow, error) {
	if len(messageIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT m.id, m.thread_id, m.kind, m.event, m.event_data, m.content_key_id,
		       COALESCE(a.agent_type, ''), COALESCE(a.name, ''),
		       COALESCE(u.display_name, '')
		FROM messages m
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN users u ON u.id = a.user_id
		WHERE m.id = ANY($1::bigint[])
	`, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("list guest message meta: %w", err)
	}
	defer rows.Close()

	var out []sessionports.GuestMessageMetaRow
	for rows.Next() {
		var (
			row          sessionports.GuestMessageMetaRow
			threadID     int64
			contentKeyID *string
		)
		if err := rows.Scan(
			&row.ID, &threadID, &row.Kind, &row.Event, &row.EventData, &contentKeyID,
			&row.AgentType, &row.AgentName, &row.UserDisplayName,
		); err != nil {
			return nil, fmt.Errorf("scan guest message meta: %w", err)
		}
		if row.EventData, err = r.crypto.openMessageEventData(threadID, contentKeyID, row.EventData); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate guest message meta: %w", err)
	}
	return out, nil
}

// ListActiveToolOutages returns disconnected tool connection records for the given machines.
func (r *SessionRepo) ListActiveToolOutages(ctx context.Context, machineIDs []int64) ([]sessionports.ActiveToolOutageRow, error) {
	if len(machineIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT tc.machine_id, tc.tool, tc.since, tc.updated_at, m.name
		FROM tool_connections tc
		JOIN machines m ON m.id = tc.machine_id
		WHERE tc.machine_id = ANY($1::bigint[])
		  AND `+toolOutageSQL, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("list active tool outages: %w", err)
	}
	defer rows.Close()

	var out []sessionports.ActiveToolOutageRow
	for rows.Next() {
		var row sessionports.ActiveToolOutageRow
		if err := rows.Scan(&row.MachineID, &row.Tool, &row.Since, &row.UpdatedAt, &row.MachineName); err != nil {
			return nil, fmt.Errorf("scan active tool outage: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active tool outages: %w", err)
	}
	return out, nil
}

// ListSessionSpawnParameters returns raw spawn action parameters for the given sessions.
func (r *SessionRepo) ListSessionSpawnParameters(ctx context.Context, sessionIDs []int64) ([]sessionports.SessionLaunchParamsRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+`
		FROM sessions s
		JOIN actions a ON a.id = s.spawn_action_id
		WHERE s.id = ANY($1::bigint[])
		  AND a.parameters IS NOT NULL
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list session spawn parameters: %w", err)
	}
	defer rows.Close()

	var out []sessionports.SessionLaunchParamsRow
	for rows.Next() {
		var (
			row         sessionports.SessionLaunchParamsRow
			keyID       *string
			ownerUserID int64
		)
		if err := rows.Scan(&row.SessionID, &row.Parameters, &keyID, &ownerUserID); err != nil {
			return nil, fmt.Errorf("scan session spawn parameters: %w", err)
		}
		if row.Parameters, err = r.crypto.openActionJSON(ownerUserID, "parameters", keyID, row.Parameters); err != nil {
			return nil, fmt.Errorf("open session %d spawn parameters: %w", row.SessionID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session spawn parameters: %w", err)
	}
	return out, nil
}

// ListCandidateOpenSessions returns open sessions owned by ownerUserID not yet in threadID.
func (r *SessionRepo) ListCandidateOpenSessions(ctx context.Context, ownerUserID, threadID int64) ([]sessionports.CandidateOpenSessionRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, s.code, COALESCE(s.role, ''), a.name, m.name, a.agent_type,
		       COALESCE(NULLIF(a.repo, ''), 'aucun'),
		       s.model,
		       sd.deliverer,
		       sd.heartbeat_at,
		       EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated')
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		WHERE s.ended_at IS NULL AND m.owner_user_id = $1
		  AND ($2::bigint = 0 OR NOT EXISTS (
		    SELECT 1 FROM thread_participants tp WHERE tp.thread_id = $2 AND tp.session_id = s.id
		  ))
		ORDER BY s.id ASC
	`, ownerUserID, threadID)
	if err != nil {
		return nil, fmt.Errorf("list candidate open sessions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.CandidateOpenSessionRow
	for rows.Next() {
		var row sessionports.CandidateOpenSessionRow
		if err := rows.Scan(
			&row.ID, &row.Code, &row.Role, &row.AgentName, &row.MachineName, &row.AgentType,
			&row.Repo, &row.Model, &row.Deliverer, &row.HeartbeatAt, &row.Hibernated,
		); err != nil {
			return nil, fmt.Errorf("scan candidate open session: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate candidate open sessions: %w", err)
	}
	return out, nil
}

// ListCandidateIdleAgents returns non-human agents without open sessions owned by ownerUserID.
func (r *SessionRepo) ListCandidateIdleAgents(ctx context.Context, ownerUserID, threadID int64) ([]sessionports.CandidateIdleAgentRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT a.name, m.id, m.name, a.agent_type, COALESCE(NULLIF(a.repo, ''), 'aucun'), a.last_seen_at
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND a.agent_type <> 'human'
		  AND NOT EXISTS (SELECT 1 FROM sessions s WHERE s.agent_id = a.id AND s.ended_at IS NULL)
		  AND ($2::bigint = 0 OR NOT EXISTS (
		    SELECT 1 FROM thread_participants tp WHERE tp.thread_id = $2 AND tp.agent_id = a.id
		  ))
		ORDER BY a.id ASC
	`, ownerUserID, threadID)
	if err != nil {
		return nil, fmt.Errorf("list candidate idle agents: %w", err)
	}
	defer rows.Close()

	var out []sessionports.CandidateIdleAgentRow
	for rows.Next() {
		var row sessionports.CandidateIdleAgentRow
		if err := rows.Scan(
			&row.AgentName, &row.MachineID, &row.MachineName, &row.AgentType,
			&row.Repo, &row.LastSeenAt,
		); err != nil {
			return nil, fmt.Errorf("scan candidate idle agent: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate candidate idle agents: %w", err)
	}
	return out, nil
}

// GetSessionOwnerUserID returns the owning user ID for sessionID, or domain.ErrNotFound.
func (r *SessionRepo) GetSessionOwnerUserID(ctx context.Context, sessionID int64) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ownerID int64
	err := q.QueryRow(ctx, `
		SELECT m.owner_user_id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1
	`, sessionID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, fmt.Errorf("check session %d owner: %w", sessionID, err)
	}
	return ownerID, nil
}

// GetServedWelcome returns the persisted served welcome sheet for sessionID, or domain.ErrNotFound.
func (r *SessionRepo) GetServedWelcome(ctx context.Context, sessionID int64) (sessionports.ServedWelcomeRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		row         sessionports.ServedWelcomeRow
		keyID       *string
		ownerUserID int64
	)
	err := q.QueryRow(ctx, `
		SELECT sw.session_id, sw.tool, sw.source, sw.body, sw.content_key_id, `+sessionOwnerUserIDSQL("sw.session_id")+`,
		       sw.characters, sw.bytes, sw.max_characters, sw.max_bytes, sw.is_short, sw.served_at
		FROM served_welcomes sw
		WHERE sw.session_id = $1
	`, sessionID).Scan(
		&row.SessionID, &row.Tool, &row.Source, &row.Body, &keyID, &ownerUserID,
		&row.Characters, &row.Bytes, &row.MaxCharacters, &row.MaxBytes,
		&row.IsShort, &row.ServedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sessionports.ServedWelcomeRow{}, domain.ErrNotFound
		}
		return sessionports.ServedWelcomeRow{}, fmt.Errorf("query served_welcomes for session %d: %w", sessionID, err)
	}
	if row.Body, err = r.crypto.readContentText(domain.OwnerContentScope("served_welcomes", "body", ownerUserID), keyID, row.Body); err != nil {
		return sessionports.ServedWelcomeRow{}, fmt.Errorf("open served_welcomes for session %d: %w", sessionID, err)
	}
	return row, nil
}

// GetUserDisplayName returns the user's non-empty display name or login, or "" if absent.
func (r *SessionRepo) GetUserDisplayName(ctx context.Context, userID int64) (string, error) {
	q := QuerierFromContext(ctx, r.pool)
	var name string
	err := q.QueryRow(ctx, `SELECT COALESCE(NULLIF(display_name, ''), login) FROM users WHERE id = $1`, userID).Scan(&name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("query user %d display name: %w", userID, err)
	}
	return name, nil
}
