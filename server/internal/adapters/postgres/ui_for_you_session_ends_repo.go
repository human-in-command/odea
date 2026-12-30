package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouSessionEndRepository = (*UIRepo)(nil)

const forYouSessionEndsSQL = `
	SELECT tr.id, tr.state, tr.reason, tr.content_key_id, tr.created_at,
	       s.id, s.code, s.role, s.adapter, a.agent_type, COALESCE(a.repo, ''), m.name, s.last_seen_at,
	       COALESCE(ra.name || '@' || rm.name, ''), COALESCE(step.state, '')
	FROM session_termination_requests tr
	JOIN sessions s ON s.id = tr.target_session_id
	JOIN agents a ON a.id = s.agent_id
	JOIN machines m ON m.id = a.machine_id
	LEFT JOIN sessions rs ON rs.id = tr.requester_session_id
	LEFT JOIN agents ra ON ra.id = rs.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN LATERAL (
		SELECT ac.state
		FROM actions ac
		WHERE ac.target_session_id = s.id AND ac.type = $2
		  AND tr.state = 'approved' AND tr.closed_at IS NOT NULL AND ac.requested_at >= tr.closed_at
		ORDER BY ac.id DESC
		LIMIT 1
	) step ON TRUE
	WHERE tr.owner_user_id = $1
	  AND tr.state IN ('pending', 'approved')
	  AND s.ended_at IS NULL
	ORDER BY tr.id
	LIMIT 50
`

func (u *UIRepo) ListForYouSessionEnds(ctx context.Context, ownerUserID int64) ([]uiports.UIForYouSessionEndRow, error) {
	rows, err := QuerierFromContext(ctx, u.pool).Query(ctx, forYouSessionEndsSQL, ownerUserID, domain.ActionTypeSessionTerminate)
	if err != nil {
		return nil, fmt.Errorf("list for you session ends: %w", err)
	}
	defer rows.Close()
	out := []uiports.UIForYouSessionEndRow{}
	for rows.Next() {
		var row uiports.UIForYouSessionEndRow
		var keyID *string
		var stored string
		if err := rows.Scan(&row.RequestID, &row.RequestState, &stored, &keyID, &row.RequestedAt,
			&row.SessionID, &row.SessionCode, &row.SessionRole, &row.Adapter, &row.AgentType, &row.Repo, &row.Machine, &row.LastSeenAt,
			&row.RequesterHandle, &row.ConnectorStep); err != nil {
			return nil, fmt.Errorf("scan for you session end: %w", err)
		}
		reason, err := u.crypto.readContentText(domain.OwnerContentScope("session_termination_requests", "reason", ownerUserID), keyID, stored)
		if err != nil {
			return nil, fmt.Errorf("open session_termination_requests.reason %d: %w", row.RequestID, err)
		}
		row.Reason = reason
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate for you session ends: %w", err)
	}
	return out, nil
}
