package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *SessionRepo) ListWaitingInvitations(ctx context.Context, agentID int64, now time.Time) ([]domain.WaitingInvitation, error) {
	var waiting []domain.WaitingInvitation
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var invitation domain.WaitingInvitation
		if err := rows.Scan(&invitation.ThreadID, &invitation.InvitedBy); err != nil {
			return err
		}
		waiting = append(waiting, invitation)
		return nil
	}, `
		SELECT pi.thread_id, COALESCE(pi.invited_by, 0)
		FROM pending_invitations pi
		JOIN threads t ON t.id = pi.thread_id
		WHERE pi.agent_id = $1 AND pi.state = 'pending' AND pi.expires_at > $2 AND t.state = 'open'
		ORDER BY pi.id
	`, agentID, now); err != nil {
		return nil, fmt.Errorf("list the invitations that wait for agent %d: %w", agentID, err)
	}
	return waiting, nil
}
