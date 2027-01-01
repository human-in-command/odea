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
		WHERE seated.id = $2 AND seated.ended_at IS NULL
		  AND held.crew_id = ` + crewIDColumn + ` AND held.seat_key IS NOT NULL AND held.ended_at IS NULL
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
