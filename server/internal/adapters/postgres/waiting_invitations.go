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
		var isByOwner bool
		var seat string
		if err := rows.Scan(&invitation.ID, &invitation.ThreadID, &invitation.InvitedBy, &invitation.InviterSession,
			&invitation.Given.CrewID, &isByOwner, &seat); err != nil {
			return err
		}
		switch {
		case isByOwner:
			invitation.Given.By = domain.CrewMember{Party: domain.PlanPartyOwner}
		case seat != "":
			invitation.Given.By = domain.CrewMember{Party: domain.PlanPartySeat, Seat: domain.SeatKey(seat)}
		}
		waiting = append(waiting, invitation)
		return nil
	}, `
		SELECT pi.id, pi.thread_id, COALESCE(pi.invited_by, 0), COALESCE(invited.caused_by_session, 0),
		       COALESCE(ag.crew_id, 0), ag.answered_by_user IS NOT NULL, COALESCE(ag.approver_seat_key, '')
		FROM pending_invitations pi
		JOIN threads t ON t.id = pi.thread_id
		LEFT JOIN messages invited ON invited.id = pi.message_id
		LEFT JOIN crew_agreements ag ON ag.id = pi.agreement_id
		WHERE pi.agent_id = $1 AND pi.state = 'pending' AND pi.expires_at > $2 AND t.state = 'open'
		ORDER BY pi.id
	`, agentID, now); err != nil {
		return nil, fmt.Errorf("list the invitations that wait for agent %d: %w", agentID, err)
	}
	return waiting, nil
}

func (r *SessionRepo) HoldInvitation(ctx context.Context, invitationID int64, now time.Time) (bool, error) {
	held, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE pending_invitations SET held_at = $2 WHERE id = $1 AND state = 'pending' AND held_at IS NULL
	`, invitationID, now)
	if err != nil {
		return false, fmt.Errorf("hold invitation %d: %w", invitationID, err)
	}
	return held.RowsAffected() > 0, nil
}

func (r *SessionRepo) TellInviter(ctx context.Context, inviterSessionID int64, line string, now time.Time) error {
	return signalCurrentRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, inviterSessionID, line, now)
}
