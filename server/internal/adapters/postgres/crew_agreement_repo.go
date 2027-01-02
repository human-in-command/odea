package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) KeepAgreement(ctx context.Context, agreement domain.CrewAgreement) (int64, error) {
	texts := ownerTextRow{values: []*string{&agreement.Request, &agreement.Why, nil}, ownerUserID: agreement.OwnerUserID}
	if err := sealOwnerTexts(r.crypto, crewAgreementTexts, &texts); err != nil {
		return 0, err
	}
	var agreementID int64
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO crew_agreements
			(crew_id, structure_id, version_number, gesture, seat_constraint, thread_constraint, thread_id,
			 asker_session_id, asker_seat_key, approver_seat_key, request, why, content_key_id, created_at, follows_id)
		VALUES ($1, $2, $3, $4, $5, $6, (SELECT id FROM threads WHERE id = $7), $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id
	`, agreement.CrewID, agreement.StructureID, agreement.Version, string(agreement.Gesture),
		nonEmptyStringPtr(string(agreement.Ground.Seat)), nonEmptyStringPtr(string(agreement.Ground.Thread)), positiveInt64Ptr(&agreement.Thread),
		agreement.AskerSession, nonEmptyStringPtr(string(agreement.Asker.Seat)), nonEmptyStringPtr(string(agreement.Approver.Seat)),
		texts.values[0], texts.values[1], texts.keyID, agreement.CreatedAt, positiveInt64Ptr(&agreement.Follows)).Scan(&agreementID); err != nil {
		return 0, fmt.Errorf("keep an agreement of crew %d: %w", agreement.CrewID, err)
	}
	return agreementID, nil
}

func (r *CrewRepo) ListPendingAgreements(ctx context.Context, crewID int64) ([]domain.CrewAgreement, error) {
	agreements, err := r.readAgreements(ctx, `ag.crew_id = $1 AND (ag.state = 'pending' OR (ag.state = 'accepted' AND EXISTS (
		SELECT 1 FROM crew_agreements next WHERE next.follows_id = ag.id AND next.state IN ('pending', 'accepted')))) ORDER BY ag.id`, crewID)
	if err != nil {
		return nil, fmt.Errorf("list the agreements that wait in crew %d: %w", crewID, err)
	}
	return agreements, nil
}

func (r *CrewRepo) ListPendingOwnerAgreements(ctx context.Context, ownerUserID int64) ([]domain.CrewAgreement, error) {
	agreements, err := r.readAgreements(ctx, `st.owner_user_id = $1 AND ag.state = 'pending'
		AND EXISTS (SELECT 1 FROM crews c WHERE c.id = ag.crew_id AND c.removed_at IS NULL) ORDER BY ag.id`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list the agreements that wait in the crews of user %d: %w", ownerUserID, err)
	}
	return agreements, nil
}

func (r *CrewRepo) FindAgreement(ctx context.Context, agreementID int64) (domain.CrewAgreement, error) {
	return r.oneAgreement(ctx, `ag.id = $1`, agreementID)
}

func (r *CrewRepo) LockAgreement(ctx context.Context, agreementID int64) (domain.CrewAgreement, error) {
	return r.oneAgreement(ctx, `ag.id = $1 FOR UPDATE OF ag`, agreementID)
}

func (r *CrewRepo) oneAgreement(ctx context.Context, whereSQL string, agreementID int64) (domain.CrewAgreement, error) {
	agreements, err := r.readAgreements(ctx, whereSQL, agreementID)
	if err != nil {
		return domain.CrewAgreement{}, fmt.Errorf("read agreement %d: %w", agreementID, err)
	}
	if len(agreements) == 0 {
		return domain.CrewAgreement{}, fmt.Errorf("agreement %d: %w", agreementID, domain.ErrNotFound)
	}
	return agreements[0], nil
}

func (r *CrewRepo) SettleAgreement(ctx context.Context, agreement domain.CrewAgreement) error {
	texts := ownerTextRow{values: []*string{&agreement.Request, &agreement.Why, nonEmptyStringPtr(agreement.AnswerReason)}, ownerUserID: agreement.OwnerUserID}
	if err := sealOwnerTexts(r.crypto, crewAgreementTexts, &texts); err != nil {
		return err
	}
	var answeredAt *time.Time
	if !agreement.AnsweredAt.IsZero() {
		answeredAt = &agreement.AnsweredAt
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crew_agreements
		SET state = $2, request = $3, why = $4, answer_reason = $5, content_key_id = $6, answered_by_session = $7, answered_by_user = $8,
		    made_thread_id = $9, made_wakeup_id = $10, answered_at = $11, approver_seat_key = $12
		WHERE id = $1
	`, agreement.ID, string(agreement.State), texts.values[0], texts.values[1], texts.values[2], texts.keyID,
		positiveInt64Ptr(&agreement.AnsweredBySession), positiveInt64Ptr(&agreement.AnsweredByUser),
		positiveInt64Ptr(&agreement.Made.ThreadID), positiveInt64Ptr(&agreement.Made.WakeupID), answeredAt,
		nonEmptyStringPtr(string(agreement.Approver.Seat))); err != nil {
		return fmt.Errorf("settle agreement %d: %w", agreement.ID, err)
	}
	return nil
}

func (r *CrewRepo) ChooseLeastLoaded(ctx context.Context, lineages []int64) (int64, error) {
	var sessionID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT relay.id
		FROM session_lineages l
		JOIN sessions relay ON relay.id = l.current_session_id
		WHERE l.id = ANY($1::bigint[]) AND relay.ended_at IS NULL
		ORDER BY (SELECT count(*) FROM request_statuses waiting
		          WHERE waiting.agent_id = relay.agent_id AND waiting.session_id = relay.id AND waiting.done_at IS NULL), relay.id
		LIMIT 1
	`, lineages).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("choose who answers for a seat: %w", err)
	}
	return sessionID, nil
}

func (r *CrewRepo) ReadRelayActor(ctx context.Context, sessionID int64) (domain.Actor, bool, error) {
	actor := domain.Actor{Kind: domain.ActorSession}
	var accountKind string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT u.id, u.login, u.kind, m.id, m.name, m.is_interface, m.launches_elsewhere,
		       relay.id, relay.code, COALESCE(relay.role, ''), a.id, a.name, a.agent_type, COALESCE(a.repo, '')
		FROM sessions asked
		LEFT JOIN session_lineages l ON l.id = asked.lineage_id
		JOIN sessions relay ON relay.id = COALESCE(l.current_session_id, asked.id)
		JOIN agents a ON a.id = relay.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN users u ON u.id = m.owner_user_id
		WHERE asked.id = $1 AND `+keepsItsPlaceSQL+` AND m.retired_at IS NULL AND u.state = 'active'
	`, sessionID).Scan(&actor.UserID, &actor.UserLogin, &accountKind, &actor.MachineID, &actor.MachineName, &actor.MachineIsInterface,
		&actor.LaunchesElsewhere, &actor.SessionID, &actor.SessionCode, &actor.SessionRole, &actor.AgentID, &actor.AgentName, &actor.AgentType, &actor.Repo)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Actor{}, false, nil
	}
	if err != nil {
		return domain.Actor{}, false, fmt.Errorf("read who relays session %d: %w", sessionID, err)
	}
	actor.AccountKind = domain.AccountKind(accountKind)
	return actor, true, nil
}

func (r *CrewRepo) ReadSessionRolesByAddress(ctx context.Context, ownerUserID int64, addresses []string) (map[string]string, error) {
	if len(addresses) == 0 {
		return nil, nil
	}
	roles := map[string]string{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var address, role string
		if err := rows.Scan(&address, &role); err != nil {
			return err
		}
		if _, known := roles[address]; !known && role != "" {
			roles[address] = role
		}
		return nil
	}, `
		SELECT a.name || '@' || m.name || '#' || s.code, COALESCE(NULLIF(relay.role, ''), s.role, '')
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_lineages l ON l.id = s.lineage_id
		LEFT JOIN sessions relay ON relay.id = l.current_session_id
		WHERE COALESCE(a.user_id, m.owner_user_id) = $1
		  AND `+sessionAddressInSQL("$2")+sessionRelaysOrderSQL, ownerUserID, addresses); err != nil {
		return nil, fmt.Errorf("read session roles by address: %w", err)
	}
	return roles, nil
}

func (r *CrewRepo) TellRelay(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, keepsItsPlaceSQL, line, now)
}

func (r *CrewRepo) readAgreements(ctx context.Context, whereSQL string, scopeID int64) ([]domain.CrewAgreement, error) {
	agreements := []domain.CrewAgreement{}
	err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		agreement, err := r.scanAgreement(rows)
		if err != nil {
			return err
		}
		agreements = append(agreements, agreement)
		return nil
	}, `
		SELECT ag.id, COALESCE(ag.follows_id, 0), ag.crew_id, ag.structure_id, ag.version_number, st.owner_user_id, ag.gesture,
		       COALESCE(ag.seat_constraint, ''), COALESCE(ag.thread_constraint, ''), COALESCE(ag.thread_id, 0),
		       ag.asker_session_id, COALESCE(asker.lineage_id, -asker.id), COALESCE(ag.asker_seat_key, ''), COALESCE(ag.approver_seat_key, ''),
		       ag.state, COALESCE(ag.answered_by_session, 0), COALESCE(ag.answered_by_user, 0),
		       COALESCE(ag.made_thread_id, 0), COALESCE(ag.made_wakeup_id, 0), ag.created_at, ag.answered_at,
		       ag.content_key_id, ARRAY[ag.request, ag.why, ag.answer_reason]
		FROM crew_agreements ag
		JOIN structures st ON st.id = ag.structure_id
		JOIN sessions asker ON asker.id = ag.asker_session_id
		WHERE `+whereSQL, scopeID)
	return agreements, err
}

func (r *CrewRepo) scanAgreement(rows pgx.Rows) (domain.CrewAgreement, error) {
	var agreement domain.CrewAgreement
	var gesture, seatGround, threadGround, askerSeat, approverSeat, state string
	var answeredAt *time.Time
	var texts ownerTextRow
	if err := rows.Scan(&agreement.ID, &agreement.Follows, &agreement.CrewID, &agreement.StructureID, &agreement.Version, &agreement.OwnerUserID, &gesture,
		&seatGround, &threadGround, &agreement.Thread, &agreement.AskerSession, &agreement.Asker.Lineage, &askerSeat, &approverSeat,
		&state, &agreement.AnsweredBySession, &agreement.AnsweredByUser, &agreement.Made.ThreadID, &agreement.Made.WakeupID,
		&agreement.CreatedAt, &answeredAt, &texts.keyID, &texts.values); err != nil {
		return domain.CrewAgreement{}, err
	}
	texts.id, texts.ownerUserID = agreement.ID, agreement.OwnerUserID
	if err := openOwnerTexts(r.crypto, crewAgreementTexts, &texts); err != nil {
		return domain.CrewAgreement{}, err
	}
	agreement.Request, agreement.Why = *texts.values[0], *texts.values[1]
	if texts.values[2] != nil {
		agreement.AnswerReason = *texts.values[2]
	}
	if answeredAt != nil {
		agreement.AnsweredAt = *answeredAt
	}
	agreement.Gesture, agreement.State = domain.StructureGestureKind(gesture), domain.CrewAgreementState(state)
	agreement.Ground = domain.StructureGround{Seat: domain.SeatConstraint(seatGround), Thread: domain.PlanThreadConstraint(threadGround)}
	agreement.Asker.Party, agreement.Asker.Seat = domain.PlanPartySeat, domain.SeatKey(askerSeat)
	agreement.Approver = domain.CrewMember{Party: domain.PlanPartyOwner}
	if approverSeat != "" {
		agreement.Approver = domain.CrewMember{Party: domain.PlanPartySeat, Seat: domain.SeatKey(approverSeat)}
	}
	return agreement, nil
}
