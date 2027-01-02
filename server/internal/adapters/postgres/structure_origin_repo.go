package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.StructureOriginRepository = (*MessagingRepo)(nil)

func holdsCrewSeatSQL(crewIDColumn string) string {
	return `EXISTS (
		SELECT 1 FROM sessions seated
		JOIN session_lineages relay ON relay.id = seated.lineage_id AND relay.current_session_id = seated.id
		JOIN seat_holds held ON held.lineage_id = relay.id
		JOIN crews held_crew ON held_crew.id = held.crew_id
		WHERE seated.id = $2 AND seated.ended_at IS NULL
		  AND held.crew_id = ` + crewIDColumn + ` AND held.seat_key IS NOT NULL AND held.ended_at IS NULL AND held.stops_since IS NULL
		  AND held_crew.removed_at IS NULL
	)`
}

func (r *MessagingRepo) ListStructureOrigins(ctx context.Context, threadID, sessionID int64) ([]domain.StructureOriginReading, error) {
	var readings []domain.StructureOriginReading
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var reading domain.StructureOriginReading
		var kind string
		origin := &reading.Origin
		if err := rows.Scan(&reading.WakeupNumber, &origin.CrewID, &origin.StructureID, &origin.Version, &kind, &origin.Key, &origin.Constraint,
			&reading.LinkedAt, &reading.Audience.OwnerUserID, &reading.Audience.HoldsSeat); err != nil {
			return err
		}
		origin.Kind = domain.StructureObject(kind)
		readings = append(readings, reading)
		return nil
	}, `
		SELECT made.number, made.crew_id, made.structure_id, made.version_number, made.plan_object, made.plan_key, made.plan_constraint,
		       made.linked_at, st.owner_user_id, `+holdsCrewSeatSQL("made.crew_id")+`
		FROM (
			SELECT 0::bigint AS number, crew_id, structure_id, version_number, plan_object, plan_key, '' AS plan_constraint, linked_at
			FROM crew_threads WHERE thread_id = $1
			UNION ALL
			SELECT w.number::bigint, cw.crew_id, cw.structure_id, cw.version_number, cw.plan_object, cw.plan_key, cw.plan_constraint, NULL::timestamptz
			FROM wakeups w JOIN crew_wakeups cw ON cw.wakeup_id = w.id
			WHERE w.thread_id = $1
		) made
		JOIN structures st ON st.id = made.structure_id
		ORDER BY made.number
	`, threadID, sessionID); err != nil {
		return nil, fmt.Errorf("read what a structure created in thread %d: %w", threadID, err)
	}
	return readings, nil
}

func (r *MessagingRepo) ListOriginAgreements(ctx context.Context, threadID, sessionID int64) ([]domain.OriginAgreement, error) {
	var agreements []domain.OriginAgreement
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var agreement domain.OriginAgreement
		var askerSeat, acceptedSeat, ownerLogin string
		if err := rows.Scan(&agreement.WakeupNumber, &agreement.CrewID, &agreement.StructureID, &agreement.Version,
			&agreement.AskedBy, &askerSeat, &agreement.AcceptedBy, &ownerLogin, &acceptedSeat,
			&agreement.Audience.OwnerUserID, &agreement.Audience.HoldsSeat); err != nil {
			return err
		}
		agreement.AcceptedAs = domain.PlanPartySeat
		if agreement.AcceptedBy == "" {
			agreement.AcceptedAs, agreement.AcceptedBy = domain.PlanPartyOwner, domain.FormatHumanHandle(ownerLogin)
		}
		agreement.AskerSeat, agreement.AcceptedSeat = domain.SeatKey(askerSeat), domain.SeatKey(acceptedSeat)
		agreements = append(agreements, agreement)
		return nil
	}, `
		SELECT COALESCE(w.number, 0)::bigint, ag.crew_id, ag.structure_id, ag.version_number,
		       asker_agent.name || '@' || asker_machine.name || '#' || asker.code, COALESCE(ag.asker_seat_key, ''),
		       COALESCE(answer_agent.name || '@' || answer_machine.name || '#' || answerer.code, ''), COALESCE(answer_user.login, ''),
		       CASE WHEN ag.answered_by_session IS NULL THEN '' ELSE COALESCE(ag.approver_seat_key, '') END,
		       st.owner_user_id, `+holdsCrewSeatSQL("ag.crew_id")+`
		FROM crew_agreements ag
		JOIN structures st ON st.id = ag.structure_id
		JOIN sessions asker ON asker.id = ag.asker_session_id
		JOIN agents asker_agent ON asker_agent.id = asker.agent_id
		JOIN machines asker_machine ON asker_machine.id = asker_agent.machine_id
		LEFT JOIN sessions answerer ON answerer.id = ag.answered_by_session
		LEFT JOIN agents answer_agent ON answer_agent.id = answerer.agent_id
		LEFT JOIN machines answer_machine ON answer_machine.id = answer_agent.machine_id
		LEFT JOIN users answer_user ON answer_user.id = ag.answered_by_user
		LEFT JOIN wakeups w ON w.id = ag.made_wakeup_id
		WHERE ag.state = 'made' AND (ag.made_thread_id = $1 OR w.thread_id = $1)
		ORDER BY ag.id
	`, threadID, sessionID); err != nil {
		return nil, fmt.Errorf("read who agreed to what was created in thread %d: %w", threadID, err)
	}
	return agreements, nil
}

func (r *MessagingRepo) ListEscalatedRequestOrigins(ctx context.Context, messageIDs []int64, sessionID int64) (map[int64]domain.StructureOriginReading, error) {
	if len(messageIDs) == 0 {
		return nil, nil
	}
	origins := make(map[int64]domain.StructureOriginReading)
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var messageID int64
		var reading domain.StructureOriginReading
		origin := &reading.Origin
		if err := rows.Scan(&messageID, &origin.CrewID, &origin.StructureID, &origin.Version, &origin.Key,
			&reading.Audience.OwnerUserID, &reading.Audience.HoldsSeat); err != nil {
			return err
		}
		origin.Kind = domain.StructureObjectSeat
		origin.Constraint = "answer_within"
		origins[messageID] = reading
		return nil
	}, `
		SELECT DISTINCT ON (rs.message_id)
		       rs.message_id, sw.crew_id, c.structure_id, c.version_number,
		       sw.left_seats[cardinality(sw.left_seats)],
		       st.owner_user_id, `+holdsCrewSeatSQL("sw.crew_id")+`
		FROM seat_waits sw
		JOIN request_statuses rs ON rs.id = sw.request_status_id
		JOIN crews c ON c.id = sw.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE rs.message_id = ANY($1::bigint[])
		  AND cardinality(sw.left_seats) > 0
		ORDER BY rs.message_id, sw.id DESC
	`, messageIDs, sessionID); err != nil {
		return nil, fmt.Errorf("read escalated request origins: %w", err)
	}
	return origins, nil
}
