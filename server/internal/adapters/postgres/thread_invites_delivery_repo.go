package postgres

import (
	"context"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadInvitesDeliveryRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListPendingAgentInvites(ctx context.Context, threadID int64) ([]messagingports.RawAgentInvite, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT p.id, p.target_agent_id, a.name, a.agent_type, p.owner_user_id,
			       COALESCE(NULLIF(u.display_name, ''), u.login),
			       COALESCE(p.requester_agent_id, 0), p.requester_handle, p.created_at
			FROM pending_agent_invites p
			JOIN agents a ON a.id = p.target_agent_id
			JOIN users u ON u.id = p.owner_user_id
			WHERE p.thread_id = $1
			  AND p.state = 'pending'
			ORDER BY p.created_at ASC, p.id ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.RawAgentInvite
	for rows.Next() {
		var row messagingports.RawAgentInvite
		if err := rows.Scan(
			&row.ID, &row.TargetAgentID, &row.TargetAgentName, &row.AgentType, &row.OwnerUserID,
			&row.OwnerName, &row.ReqAgentID, &row.ReqH, &row.CreatedAt,
		); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListPendingInvitations(ctx context.Context, threadID int64) ([]messagingports.RawInvitation, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT pi.id, pi.agent_id, a.name, a.agent_type, m.name, COALESCE(m.owner_user_id, 0),
			       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
			       pi.created_at, pi.expires_at
			FROM pending_invitations pi
			JOIN agents a ON a.id = pi.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN users ou ON ou.id = m.owner_user_id
			WHERE pi.thread_id = $1
			  AND pi.state = 'pending'
			ORDER BY pi.created_at ASC, pi.id ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.RawInvitation
	for rows.Next() {
		var row messagingports.RawInvitation
		if err := rows.Scan(&row.ID, &row.AgID, &row.AgName, &row.AgType, &row.MachName, &row.OwnerUID, &row.OwnerName, &row.CreatedAt, &row.ExpiresAt); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListRecentHumanMessages(ctx context.Context, threadID, userID int64) ([]messagingports.HumanMessageRef, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT m.id, m.author_agent
			FROM messages m
			WHERE m.thread_id = $1
			  AND m.author_agent = ANY(ARRAY(SELECT id FROM agents WHERE user_id = $2 AND agent_type = 'human'))
			  AND m.deleted_at IS NULL AND m.archived_at IS NULL
			ORDER BY m.id DESC
			LIMIT 20
		`, threadID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.HumanMessageRef
	for rows.Next() {
		var row messagingports.HumanMessageRef
		if err := rows.Scan(&row.ID, &row.AuthorAgent); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadReceipts(ctx context.Context, threadID, authorID int64) ([]messagingports.ReceiptRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `SELECT r.received_upto, MIN(p.reads_from)
					FROM thread_receipts r
					JOIN sessions s ON s.id = r.session_id
					JOIN agents a ON a.id = s.agent_id AND a.agent_type <> 'human'
					JOIN thread_participants p ON p.thread_id = r.thread_id AND p.agent_id = s.agent_id
					  AND (p.session_id IS NULL OR p.session_id = r.session_id)
					WHERE r.thread_id = $1 AND s.agent_id <> $2
					GROUP BY r.session_id, r.received_upto
				`, threadID, authorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ReceiptRow
	for rows.Next() {
		var row messagingports.ReceiptRow
		if rows.Scan(&row.Upto, &row.ReadsFrom) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListRecipientBoxes(ctx context.Context, threadID, authorID int64) ([]messagingports.RecipientBoxRow, error) {
	windowSeconds := int(domain.ConnectorPulseWindow.Seconds())
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT s.id,
		       s.inbox_msg_cursor,
		       MIN(p.reads_from),
		       s.ended_at IS NOT NULL,
		       EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated'),
		       m.retired_at IS NOT NULL,
		       s.push_paused_at IS NOT NULL,
		       COALESCE(s.delivery_blocked, ''),
		       COALESCE(sd.deliverer, s.deliverer, ''),
		       s.last_seen_at,
		       COALESCE(sd.heartbeat_at, s.deliverer_at)
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id AND a.agent_type <> 'human'
		JOIN machines m ON m.id = a.machine_id
		JOIN thread_participants p ON p.thread_id = $1 AND p.agent_id = s.agent_id
		  AND (p.session_id IS NULL OR p.session_id = s.id)
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		WHERE s.ended_at IS NULL
		  AND s.agent_id <> $2
		  AND COALESCE(s.delivery_blocked, '') = ''
		  AND COALESCE(sd.deliverer, s.deliverer) = 'connector'
		  AND m.retired_at IS NULL
		  AND s.push_paused_at IS NULL
		  AND NOT EXISTS (
		      SELECT 1 FROM handoffs h
		      WHERE h.session_id = s.id AND h.state = 'hibernated'
		  )
		  AND COALESCE(sd.heartbeat_at, s.deliverer_at, s.last_seen_at) >= now() - ($3 * interval '1 second')
		GROUP BY s.id, s.inbox_msg_cursor, s.ended_at, m.retired_at, s.push_paused_at,
		         s.delivery_blocked, sd.deliverer, s.deliverer, s.last_seen_at,
		         sd.heartbeat_at, s.deliverer_at
	`, threadID, authorID, windowSeconds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var (
		out        []messagingports.RecipientBoxRow
		sessionIDs []int64
	)
	for rows.Next() {
		var row messagingports.RecipientBoxRow
		if rows.Scan(
			&row.SessionID,
			&row.BoxUpto,
			&row.ReadsFrom,
			&row.Ended,
			&row.Hibernated,
			&row.MachineRetired,
			&row.PushPaused,
			&row.DeliveryBlocked,
			&row.Deliverer,
			&row.LastSeenAt,
			&row.HeartbeatAt,
		) == nil {
			out = append(out, row)
			sessionIDs = append(sessionIDs, row.SessionID)
		}
	}
	if len(sessionIDs) > 0 {
		states, err := NewOrchestrationRepo(r.pool).GetDeliverySessionStates(ctx, sessionIDs)
		if err != nil {
			return nil, err
		}
		filtered := make([]messagingports.RecipientBoxRow, 0, len(out))
		for _, row := range out {
			if st, ok := states[row.SessionID]; ok && st.DeliveryHeld() {
				continue
			}
			filtered = append(filtered, row)
		}
		out = filtered
	}
	return out, nil
}
