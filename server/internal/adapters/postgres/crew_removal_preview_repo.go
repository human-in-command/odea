package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.CrewRemovalPreviewRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ReadCrewRemovalFacts(ctx context.Context, ownerUserID, crewID, structureID int64, now time.Time) (domain.CrewRemovalFacts, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var facts domain.CrewRemovalFacts
	if err := querier.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM crews c WHERE c.structure_id = $2 AND c.removed_at IS NULL),
			EXISTS (
				SELECT 1 FROM structure_change_crews touched
				JOIN structure_changes ch ON ch.id = touched.change_id
				WHERE touched.crew_id = $1 AND touched.state = 'waiting' AND ch.gesture = 'remove'
			),
			(SELECT count(*)::int FROM crew_agreements ag WHERE ag.crew_id = $1 AND ag.state = 'pending'),
			(SELECT count(*)::int FROM wakeups w JOIN crew_wakeups cw ON cw.wakeup_id = w.id
			 WHERE cw.crew_id = $1 AND w.state = 'active')
	`, crewID, structureID).Scan(&facts.ActiveCrewCount, &facts.WaitingRemoval, &facts.PendingAgreements, &facts.ScheduledWakeups); err != nil {
		return facts, fmt.Errorf("read removal summary of crew %d: %w", crewID, err)
	}
	var err error
	if facts.Sessions, err = readRemovalSessions(ctx, querier, crewID); err != nil {
		return facts, err
	}
	if facts.Threads, err = r.readRemovalThreads(ctx, querier, ownerUserID, crewID, now); err != nil {
		return facts, err
	}
	if facts.OpenRequests, err = readRemovalOpenRequests(ctx, querier, crewID); err != nil {
		return facts, err
	}
	return facts, nil
}

func readRemovalSessions(ctx context.Context, querier Querier, crewID int64) ([]domain.CrewRemovalSessionFact, error) {
	var sessions []domain.CrewRemovalSessionFact
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var fact domain.CrewRemovalSessionFact
		var seat, countsFor string
		if err := rows.Scan(
			&fact.SessionID, &fact.ActionID, &seat, &countsFor,
			&fact.Handle, &fact.Role, &fact.MachineName,
			&fact.ConnectorSeenAt, &fact.SessionSeenAt,
			&fact.IsAsleep, &fact.OpenRequests, &fact.IsLaunched,
		); err != nil {
			return err
		}
		fact.Seat, fact.CountsFor = domain.SeatKey(seat), domain.SeatKey(countsFor)
		sessions = append(sessions, fact)
		return nil
	}, `
		SELECT COALESCE(relay.id, 0),
		       COALESCE(h.action_id, 0),
		       COALESCE(h.seat_key, ''),
		       COALESCE(h.counts_for_key, ''),
		       CASE WHEN relay.id IS NOT NULL THEN COALESCE(a.name || COALESCE('@' || m.name, '') || '#' || relay.code, '') ELSE '' END,
		       COALESCE(relay.role, ''),
		       COALESCE(m.name, ''),
		       CASE WHEN m.id IS NOT NULL THEN `+connectorLastSeenSQL+` END,
		       CASE WHEN m.id IS NOT NULL THEN (
		           SELECT MAX(s.last_seen_at) FROM sessions s JOIN agents ma ON ma.id = s.agent_id
		           WHERE ma.machine_id = m.id AND s.ended_at IS NULL
		       ) END,
		       COALESCE((SELECT ho.state = 'hibernated' FROM handoffs ho
		                 WHERE ho.session_id = relay.id AND ho.state IN ('handoff_note', 'launch', 'hibernated')
		                 ORDER BY ho.id DESC LIMIT 1), FALSE),
		       CASE WHEN relay.id IS NOT NULL THEN (
		           SELECT count(*)::int
		           FROM request_statuses rs
		           JOIN messages msg ON msg.id = rs.message_id
		           JOIN threads t ON t.id = msg.thread_id
		           WHERE rs.session_id = relay.id AND rs.left_at IS NULL
		             AND msg.kind = 'request' AND msg.deleted_at IS NULL AND msg.withdrawn_at IS NULL
		             AND t.state = 'open' AND t.archived_at IS NULL
		             AND `+openRequestRowSQL("msg", "rs")+`
		       ) ELSE 0 END,
		       h.action_id IS NOT NULL
		FROM seat_holds h
		LEFT JOIN session_lineages l ON l.id = h.lineage_id
		LEFT JOIN sessions relay ON relay.id = l.current_session_id
		LEFT JOIN agents a ON a.id = relay.agent_id
		LEFT JOIN actions act ON act.id = h.action_id
		LEFT JOIN installations inst ON inst.id = act.target_installation_id
		LEFT JOIN machines m ON m.id = COALESCE(a.machine_id, inst.machine_id)
		WHERE h.crew_id = $1 AND h.ended_at IS NULL AND h.stops_since IS NULL
		  AND (h.lineage_id IS NOT NULL OR act.state IN ('requested', 'in_progress', 'done'))
		ORDER BY h.started_at, h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("read sessions for removal preview of crew %d: %w", crewID, err)
	}
	return sessions, nil
}

func (r *CrewRepo) readRemovalThreads(ctx context.Context, querier Querier, ownerUserID, crewID int64, now time.Time) ([]domain.CrewRemovalThreadFact, error) {
	var threads []domain.CrewRemovalThreadFact
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var fact domain.CrewRemovalThreadFact
		var subject, planObject string
		var keyID *string
		if err := rows.Scan(
			&fact.ThreadID, &subject, &keyID, &planObject, &fact.PlanKey,
			&fact.IsLinked, &fact.IsOpen, &fact.OpenRequests, &fact.HasExternalParticipants,
		); err != nil {
			return err
		}
		var err error
		fact.Subject, err = r.crypto.readOptionalThreadText(fact.ThreadID, "subject", keyID, &subject)
		if err != nil {
			return err
		}
		fact.PlanObject = domain.CrewRemovalThreadObject(planObject)
		threads = append(threads, fact)
		return nil
	}, `
		SELECT t.id, t.subject, t.content_key_id, ct.plan_object, ct.plan_key,
		       ct.linked_at IS NOT NULL, t.state = 'open',
		       (
		           SELECT count(DISTINCT msg.id)::int
		           FROM request_statuses rs
		           JOIN messages msg ON msg.id = rs.message_id
		           WHERE msg.thread_id = t.id AND rs.left_at IS NULL
		             AND msg.kind = 'request' AND msg.deleted_at IS NULL AND msg.withdrawn_at IS NULL
		             AND t.state = 'open' AND t.archived_at IS NULL
		             AND `+openRequestRowSQL("msg", "rs")+`
		       ),
		       EXISTS (
		           SELECT 1
		           FROM thread_participants tp
		           JOIN agents a ON a.id = tp.agent_id
		           LEFT JOIN machines m ON m.id = a.machine_id
		           LEFT JOIN sessions s ON s.id = tp.session_id
		           WHERE tp.thread_id = t.id
		             AND NOT (a.agent_type = 'human' AND a.user_id = $2)
		             AND (
		                 (a.agent_type = 'human' AND a.user_id IS DISTINCT FROM $2)
		                 OR (a.agent_type = 'guest' AND EXISTS (
		                     SELECT 1 FROM gateways g
		                     WHERE g.thread_id = tp.thread_id AND g.agent_id = tp.agent_id
		                       AND g.revoked_at IS NULL AND g.expires_at > $3
		                 ))
		                 OR (a.agent_type NOT IN ('human', 'guest')
		                     AND (
		                         tp.session_id IS NULL
		                         OR s.ended_at IS NULL
		                         OR EXISTS (
		                             SELECT 1 FROM handoffs ho
		                             WHERE ho.session_id = tp.session_id AND ho.state IN ('hibernated', 'launch')
		                         )
		                     )
		                     AND (
		                         COALESCE(m.owner_user_id, a.user_id) IS DISTINCT FROM $2
		                         OR tp.session_id IS NULL
		                         OR NOT EXISTS (
		                             SELECT 1 FROM seat_holds sh
		                             WHERE sh.crew_id = $1 AND sh.lineage_id = s.lineage_id AND sh.ended_at IS NULL
		                         )
		                     ))
		             )
		       )
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		WHERE ct.crew_id = $1 AND ct.left_plan_at IS NULL
		  AND (ct.linked_at IS NOT NULL OR t.state = 'open')
		ORDER BY ct.plan_object, t.id
	`, crewID, ownerUserID, now); err != nil {
		return nil, fmt.Errorf("read threads for removal preview of crew %d: %w", crewID, err)
	}
	return threads, nil
}

func readRemovalOpenRequests(ctx context.Context, querier Querier, crewID int64) (int, error) {
	var total int
	if err := querier.QueryRow(ctx, `
		SELECT count(DISTINCT msg.id)::int
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN threads t ON t.id = msg.thread_id
		WHERE rs.left_at IS NULL
		  AND msg.kind = 'request' AND msg.deleted_at IS NULL AND msg.withdrawn_at IS NULL
		  AND t.state = 'open' AND t.archived_at IS NULL
		  AND `+openRequestRowSQL("msg", "rs")+`
		  AND (
		      EXISTS (
		          SELECT 1 FROM seat_holds h
		          JOIN session_lineages l ON l.id = h.lineage_id
		          WHERE h.crew_id = $1 AND h.ended_at IS NULL AND l.current_session_id = rs.session_id
		      )
		      OR EXISTS (
		          SELECT 1 FROM crew_threads ct
		          WHERE ct.crew_id = $1 AND ct.thread_id = t.id
		            AND ct.linked_at IS NULL AND ct.left_plan_at IS NULL
		      )
		  )
	`, crewID).Scan(&total); err != nil {
		return 0, fmt.Errorf("count open requests for removal preview of crew %d: %w", crewID, err)
	}
	return total, nil
}
