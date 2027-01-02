package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func readSeatLoad(ctx context.Context, querier Querier, lineageID int64, since time.Time) (domain.WelcomeSeatLoad, error) {
	var load domain.WelcomeSeatLoad
	if err := querier.QueryRow(ctx, `
		WITH relays AS (
			SELECT id, agent_id FROM sessions WHERE lineage_id = $1
		),
		followed AS (
			SELECT p.thread_id, min(p.reads_from) AS reads_from
			FROM thread_participants p
			JOIN relays r ON r.id = p.session_id OR (p.session_id IS NULL AND r.agent_id = p.agent_id)
			GROUP BY p.thread_id
		),
		received AS (
			SELECT m.author_session AS session_id, m.author_agent AS agent_id
			FROM followed f
			JOIN messages m ON m.thread_id = f.thread_id AND m.id >= f.reads_from
			WHERE m.created_at >= $2 AND m.deleted_at IS NULL AND m.archived_at IS NULL
			  AND m.kind IN ('message', 'request')
			  AND NOT EXISTS (SELECT 1 FROM relays r WHERE r.id = m.author_session)
			  AND CASE
			        WHEN EXISTS (SELECT 1 FROM request_statuses q WHERE q.message_id = m.id) THEN EXISTS (
			          SELECT 1 FROM request_statuses q
			          JOIN relays r ON r.id = q.session_id OR (q.session_id IS NULL AND r.agent_id = q.agent_id)
			          WHERE q.message_id = m.id
			        )
			        WHEN m.for_session IS NOT NULL THEN m.for_session IN (SELECT id FROM relays)
			        ELSE m.for_agent IS NULL OR m.for_agent IN (SELECT agent_id FROM relays)
			      END
		),
		sent AS (
			SELECT m.id, m.thread_id, m.for_session, m.for_agent,
			       EXISTS (SELECT 1 FROM request_statuses q WHERE q.message_id = m.id) AS asked
			FROM relays r
			JOIN messages m ON m.author_session = r.id
			WHERE m.created_at >= $2 AND m.deleted_at IS NULL AND m.archived_at IS NULL
			  AND m.kind IN ('message', 'request')
		),
		met AS (
			SELECT session_id, agent_id FROM received
			UNION
			SELECT q.session_id, q.agent_id
			FROM sent
			JOIN request_statuses q ON q.message_id = sent.id
			UNION
			SELECT for_session, for_agent FROM sent
			WHERE NOT asked AND (for_session IS NOT NULL OR for_agent IS NOT NULL)
			UNION
			SELECT p.session_id, p.agent_id
			FROM sent
			JOIN thread_participants p ON p.thread_id = sent.thread_id
			WHERE NOT sent.asked AND sent.for_session IS NULL AND sent.for_agent IS NULL
		),
		others AS (
			SELECT DISTINCT
			       COALESCE(s.lineage_id, 0) AS lineage_id,
			       CASE WHEN s.lineage_id IS NULL THEN COALESCE(met.session_id, 0) ELSE 0 END AS session_id,
			       CASE WHEN met.session_id IS NULL THEN met.agent_id ELSE 0 END AS agent_id
			FROM met
			LEFT JOIN sessions s ON s.id = met.session_id
			WHERE s.lineage_id IS DISTINCT FROM $1
			  AND (met.session_id IS NOT NULL OR met.agent_id NOT IN (SELECT agent_id FROM relays))
		)
		SELECT (SELECT count(*) FROM received)::int, (SELECT count(*) FROM sent)::int, (SELECT count(*) FROM others)::int
	`, lineageID, since).Scan(&load.Received, &load.Sent, &load.Others); err != nil {
		return domain.WelcomeSeatLoad{}, fmt.Errorf("count the messages of lineage %d since its seat: %w", lineageID, err)
	}
	return load, nil
}
