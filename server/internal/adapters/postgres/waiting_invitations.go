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
	var agreements []int64
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var invitation domain.WaitingInvitation
		var agreementID int64
		if err := rows.Scan(&invitation.ID, &invitation.ThreadID, &invitation.InvitedBy, &invitation.InviterSession, &agreementID); err != nil {
			return err
		}
		waiting, agreements = append(waiting, invitation), append(agreements, agreementID)
		return nil
	}, `
		SELECT pi.id, pi.thread_id, COALESCE(pi.invited_by, 0), COALESCE(invited.caused_by_session, 0), COALESCE(pi.agreement_id, 0)
		FROM pending_invitations pi
		JOIN threads t ON t.id = pi.thread_id
		JOIN agents a ON a.id = pi.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN messages invited ON invited.id = pi.message_id
		WHERE pi.agent_id = $1 AND pi.state = 'pending' AND pi.expires_at > $2 AND t.state = 'open'
		  AND NOT `+stoppedByLinkSQL+`
		ORDER BY pi.id
	`, agentID, now); err != nil {
		return nil, fmt.Errorf("list the invitations that wait for agent %d: %w", agentID, err)
	}
	for index, agreementID := range agreements {
		if agreementID == 0 {
			continue
		}
		var err error
		if waiting[index].Given, err = readGivenAgreements(ctx, QuerierFromContext(ctx, r.pool), agreementID); err != nil {
			return nil, err
		}
	}
	return waiting, nil
}

func readGivenAgreements(ctx context.Context, querier Querier, agreementID int64) ([]domain.GivenAgreement, error) {
	var given []domain.GivenAgreement
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var agreement domain.CrewAgreement
		var seat string
		if err := rows.Scan(&agreement.CrewID, &agreement.AnsweredByUser, &seat); err != nil {
			return err
		}
		agreement.Approver.Seat = domain.SeatKey(seat)
		given = append(given, agreement.Given())
		return nil
	}, `
		WITH RECURSIVE chain AS (
			SELECT id, follows_id, crew_id, answered_by_user, approver_seat_key FROM crew_agreements WHERE id = $1
			UNION
			SELECT ag.id, ag.follows_id, ag.crew_id, ag.answered_by_user, ag.approver_seat_key
			FROM crew_agreements ag JOIN chain ON ag.id = chain.follows_id
		)
		SELECT crew_id, COALESCE(answered_by_user, 0), COALESCE(approver_seat_key, '') FROM chain ORDER BY id
	`, agreementID); err != nil {
		return nil, fmt.Errorf("read who agreed in agreement %d: %w", agreementID, err)
	}
	return given, nil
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
