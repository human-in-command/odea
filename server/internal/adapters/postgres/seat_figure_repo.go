package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.FigureRepository = (*CrewRepo)(nil)

var figureEventsSQL = `
	WITH crew AS (
		SELECT c.id, c.removed_at FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE st.id = $2 AND st.owner_user_id = $1
	), received AS (
		SELECT rs.id, m.id AS message_id, h.seat_key, rs.done_at, rs.left_at, h.started_at, h.ended_at,
		       COALESCE(wait.asked_at, GREATEST(m.created_at, h.started_at)) AS arrived_at
		FROM crew
		JOIN seat_holds h ON h.crew_id = crew.id AND h.seat_key IS NOT NULL AND (h.ended_at IS NULL OR h.ended_at >= $3)
		JOIN sessions s ON s.lineage_id = h.lineage_id
		JOIN request_statuses rs ON rs.agent_id = s.agent_id AND rs.session_id = s.id
		JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		LEFT JOIN seat_waits wait ON wait.request_status_id = rs.id AND wait.crew_id = h.crew_id AND wait.seat_key = h.seat_key
		WHERE m.created_at < COALESCE(h.ended_at, 'infinity')
		  AND COALESCE(rs.done_at, rs.closed_at, rs.left_at, 'infinity') >= h.started_at
	), held AS (
		SELECT h.id, h.seat_key, s.id AS session_id, s.agent_id
		FROM crew
		JOIN seat_holds h ON h.crew_id = crew.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions s ON s.id = l.current_session_id
		WHERE crew.removed_at IS NULL
	)
	SELECT 'request', seat_key, message_id::text, arrived_at, 0::float8
	FROM received WHERE arrived_at >= $3 AND arrived_at <= $4
	UNION ALL
	SELECT 'answer', seat_key, id::text, done_at, EXTRACT(EPOCH FROM done_at - arrived_at)::float8
	FROM received
	WHERE done_at >= $3 AND done_at <= $4 AND left_at IS NULL AND done_at >= started_at AND (ended_at IS NULL OR done_at <= ended_at)
	UNION ALL
	SELECT 'launch', COALESCE(h.seat_key, h.counts_for_key), h.id::text, h.started_at, 0::float8
	FROM crew JOIN seat_holds h ON h.crew_id = crew.id
	WHERE h.action_id IS NOT NULL AND h.started_at >= $3 AND h.started_at <= $4
	  AND h.end_reason IS DISTINCT FROM 'launch_failed' AND h.ended_at IS DISTINCT FROM h.started_at
	UNION ALL
	SELECT 'refusal', COALESCE(seen.author_seat_key, ''), 'gesture ' || seen.id, seen.created_at, 0::float8
	FROM crew JOIN structure_observations seen ON seen.crew_id = crew.id AND seen.structure_id = $2
	WHERE seen.verdict = 'no' AND seen.gesture <> ALL($5::text[]) AND seen.created_at >= $3 AND seen.created_at <= $4
	  AND 'block' = (SELECT touched.mode FROM structure_change_crews touched
	                 WHERE touched.crew_id = crew.id AND touched.state = 'applied' AND touched.settled_at <= seen.created_at
	                 ORDER BY touched.settled_at DESC, touched.change_id DESC LIMIT 1)
	UNION ALL
	SELECT 'refusal', COALESCE(asked.asker_seat_key, ''), 'agreement ' || asked.id, asked.answered_at, 0::float8
	FROM crew JOIN crew_agreements asked ON asked.crew_id = crew.id AND asked.structure_id = $2
	WHERE asked.state = 'refused' AND asked.answered_at >= $3 AND asked.answered_at <= $4
	UNION ALL
	SELECT 'agent', seat_key, id::text, $4, 0::float8 FROM held
	UNION ALL
	SELECT 'waiting', held.seat_key, m.id::text, $4, 0::float8
	FROM held
	JOIN request_statuses rs ON rs.agent_id = held.agent_id AND rs.session_id = held.session_id AND rs.left_at IS NULL
	JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
	JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
	WHERE ` + openRequestRowSQL("m", "rs")

func (r *CrewRepo) ListFigureEvents(ctx context.Context, ownerUserID, structureID int64, since, now time.Time) ([]domain.FigureEvent, error) {
	var events []domain.FigureEvent
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var event domain.FigureEvent
		var kind, seat string
		var waited float64
		if err := rows.Scan(&kind, &seat, &event.Record, &event.At, &waited); err != nil {
			return err
		}
		event.Kind, event.Seat = domain.FigureKind(kind), domain.SeatKey(seat)
		event.Waited = time.Duration(waited * float64(time.Second))
		events = append(events, event)
		return nil
	}, figureEventsSQL, ownerUserID, structureID, since, now, domain.UnblockedGestures()); err != nil {
		return nil, fmt.Errorf("list the figures of structure %d: %w", structureID, err)
	}
	return events, nil
}
