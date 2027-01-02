package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.SeatWorkRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListOpenRequests(ctx context.Context, sessionIDs, threadIDs []int64) ([]domain.SeatWorkRequest, error) {
	var requests []domain.SeatWorkRequest
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var request domain.SeatWorkRequest
		var subject string
		var keyID *string
		if err := rows.Scan(&request.MessageID, &request.ThreadID, &subject, &keyID, &request.IsBeforeLink); err != nil {
			return err
		}
		var err error
		request.Subject, err = r.crypto.readOptionalThreadText(request.ThreadID, "subject", keyID, &subject)
		requests = append(requests, request)
		return err
	}, `
		SELECT DISTINCT m.id, t.id, t.subject, t.content_key_id, `+askedBeforeLinkSQL("m")+`
		FROM request_statuses rs
		JOIN messages m ON m.id = rs.message_id
		JOIN threads t ON t.id = m.thread_id
		WHERE rs.session_id = ANY($1::bigint[]) AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		  AND t.state = 'open' AND t.archived_at IS NULL AND ($2::bigint[] IS NULL OR t.id = ANY($2::bigint[]))
		  AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id
	`, sessionIDs, threadIDs); err != nil {
		return nil, fmt.Errorf("list the open requests of sessions %v: %w", sessionIDs, err)
	}
	return requests, nil
}

func (r *CrewRepo) ListOpenedThreads(ctx context.Context, crewID int64, seat domain.SeatKey) ([]domain.SeatWorkThread, error) {
	var threads []domain.SeatWorkThread
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var thread domain.SeatWorkThread
		var subject string
		var keyID *string
		if err := rows.Scan(&thread.ThreadID, &subject, &keyID); err != nil {
			return err
		}
		var err error
		thread.Subject, err = r.crypto.readOptionalThreadText(thread.ThreadID, "subject", keyID, &subject)
		threads = append(threads, thread)
		return err
	}, `
		SELECT t.id, t.subject, t.content_key_id
		FROM crew_threads ct JOIN threads t ON t.id = ct.thread_id
		WHERE ct.crew_id = $1 AND ct.plan_object = 'template' AND ct.opened_by_seat = $2
		  AND t.state = 'open' AND t.archived_at IS NULL
		ORDER BY t.id
	`, crewID, string(seat)); err != nil {
		return nil, fmt.Errorf("list the threads opened by seat %s of crew %d: %w", seat, crewID, err)
	}
	return threads, nil
}

func (r *CrewRepo) ListRequestReaders(ctx context.Context, messageIDs, sessionIDs []int64) (map[int64][]int64, error) {
	readers := map[int64][]int64{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var messageID, sessionID int64
		err := rows.Scan(&messageID, &sessionID)
		readers[messageID] = append(readers[messageID], sessionID)
		return err
	}, `
		SELECT m.id, holder.id
		FROM messages m JOIN sessions holder ON holder.id = ANY($2::bigint[])
		WHERE m.id = ANY($1::bigint[]) AND NOT `+pastRequestClosedSQL("m", "holder")+`
		ORDER BY m.id, holder.id
	`, messageIDs, sessionIDs); err != nil {
		return nil, fmt.Errorf("list which of the sessions %v may read the requests %v: %w", sessionIDs, messageIDs, err)
	}
	return readers, nil
}

func (r *CrewRepo) PassRequests(ctx context.Context, pass domain.SeatRequestPass, now time.Time) ([]int64, error) {
	var passed []int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		var err error
		if passed, err = listRequestsToPass(txCtx, querier, pass); err != nil || len(passed) == 0 {
			return err
		}
		if _, err := querier.Exec(txCtx, `
			DELETE FROM request_statuses former
			USING messages m
			WHERE m.id = former.message_id AND former.message_id = ANY($1::bigint[]) AND former.session_id = ANY($2::bigint[])
			  AND `+openRequestRowSQL("m", "former")+`
			  AND (EXISTS (SELECT 1 FROM request_statuses kept WHERE kept.message_id = former.message_id AND kept.session_id = $3)
			       OR EXISTS (SELECT 1 FROM request_statuses kept WHERE kept.message_id = former.message_id
			                  AND kept.session_id = ANY($2::bigint[]) AND kept.id < former.id AND `+openRequestRowSQL("m", "kept")+`))
		`, passed, pass.FromSessions, pass.ToSession); err != nil {
			return fmt.Errorf("drop the requests that session %d already has: %w", pass.ToSession, err)
		}
		if err := restartSeatWaits(txCtx, querier, passed, pass, now); err != nil {
			return err
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE request_statuses rs
			SET agent_id = holder.agent_id, session_id = holder.id, started_at = NULL, eta_minutes = NULL,
			    received_at = NULL, received_mode = NULL, received_session = NULL
			FROM sessions holder, messages m
			WHERE holder.id = $3 AND m.id = rs.message_id AND rs.message_id = ANY($1::bigint[]) AND rs.session_id = ANY($2::bigint[])
			  AND `+openRequestRowSQL("m", "rs")+`
		`, passed, pass.FromSessions, pass.ToSession); err != nil {
			return fmt.Errorf("pass requests to session %d: %w", pass.ToSession, err)
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE messages m SET for_agent = holder.agent_id, for_session = holder.id
			FROM sessions holder
			WHERE holder.id = $3 AND m.id = ANY($1::bigint[]) AND m.for_session = ANY($2::bigint[])
		`, passed, pass.FromSessions, pass.ToSession); err != nil {
			return fmt.Errorf("address requests to session %d: %w", pass.ToSession, err)
		}
		return enterForRequests(txCtx, querier, r.crypto, passed, pass.ToSession, now)
	})
	return passed, err
}

func restartSeatWaits(ctx context.Context, querier Querier, messageIDs []int64, pass domain.SeatRequestPass, now time.Time) error {
	if _, err := querier.Exec(ctx, `
		INSERT INTO seat_waits (crew_id, request_status_id, seat_key, asked_at, has_announced, is_at_requester, left_seats, wakes_holder)
		SELECT receiving.crew_id, rs.id, receiving.seat_key, $4::timestamptz, rs.eta_minutes IS NOT NULL, FALSE,
		       array_remove(ARRAY[NULLIF(leaving.seat_key, receiving.seat_key)], NULL), TRUE
		FROM request_statuses rs
		JOIN messages m ON m.id = rs.message_id
		JOIN sessions former ON former.id = rs.session_id
		JOIN sessions holder ON holder.id = $3
		JOIN seat_holds receiving ON receiving.lineage_id = holder.lineage_id AND receiving.ended_at IS NULL AND receiving.seat_key IS NOT NULL
		LEFT JOIN seat_holds leaving ON leaving.lineage_id = former.lineage_id AND leaving.crew_id = receiving.crew_id AND leaving.ended_at IS NULL
		WHERE rs.message_id = ANY($1::bigint[]) AND rs.session_id = ANY($2::bigint[]) AND `+openRequestRowSQL("m", "rs")+`
		ON CONFLICT (request_status_id) WHERE request_status_id IS NOT NULL
		DO UPDATE SET crew_id = EXCLUDED.crew_id, seat_key = EXCLUDED.seat_key, asked_at = EXCLUDED.asked_at, reminded_at = NULL, wakes_holder = TRUE,
		              has_announced = seat_waits.has_announced OR EXCLUDED.has_announced, is_at_requester = FALSE,
		              left_seats = seat_waits.left_seats || EXCLUDED.left_seats
	`, messageIDs, pass.FromSessions, pass.ToSession, now); err != nil {
		return fmt.Errorf("count again the time of the requests passed to session %d: %w", pass.ToSession, err)
	}
	return nil
}

func listRequestsToPass(ctx context.Context, querier Querier, pass domain.SeatRequestPass) ([]int64, error) {
	var requests []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var messageID int64
		err := rows.Scan(&messageID)
		requests = append(requests, messageID)
		return err
	}, `
		SELECT m.id
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		JOIN sessions holder ON holder.id = $3
		LEFT JOIN sessions author ON author.id = m.author_session
		WHERE m.id = ANY($1::bigint[]) AND author.lineage_id IS DISTINCT FROM holder.lineage_id
		  AND NOT `+pastRequestClosedSQL("m", "holder")+`
		  AND EXISTS (SELECT 1 FROM request_statuses rs WHERE rs.message_id = m.id AND rs.session_id = ANY($2::bigint[]) AND `+openRequestRowSQL("m", "rs")+`)
		  AND NOT EXISTS (SELECT 1 FROM request_statuses rs WHERE rs.message_id = m.id AND rs.session_id = holder.id AND NOT `+openRequestRowSQL("m", "rs")+`)
		  AND ((t.scope = 'personal' AND t.owner_user_id = $4)
		       OR EXISTS (SELECT 1 FROM thread_participants already
		                  WHERE already.thread_id = t.id AND already.agent_id = holder.agent_id
		                    AND (already.session_id IS NULL OR already.session_id = holder.id))
		       OR (t.scope = 'team' AND t.team_id IS NOT NULL AND t.state = 'open' AND EXISTS (
		                  SELECT 1 FROM crew_threads ct
		                  JOIN crews c ON c.id = ct.crew_id AND c.removed_at IS NULL
		                  JOIN structures st ON st.id = c.structure_id AND st.owner_user_id = $4
		                  JOIN seat_holds h ON h.crew_id = ct.crew_id AND h.lineage_id = holder.lineage_id AND h.ended_at IS NULL
		                  WHERE ct.thread_id = t.id AND ct.plan_object = 'template'
		                    AND EXISTS (
		                        SELECT 1 FROM team_members tm
		                        JOIN teams team ON team.id = tm.team_id
		                        LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		                        WHERE tm.team_id = t.team_id AND tm.user_id = st.owner_user_id
		                          AND COALESCE(mb.role, 'member') <> 'guest'
		                    )
		                    AND EXISTS (
		                        SELECT 1 FROM request_statuses rs
		                        JOIN sessions sender ON sender.id = rs.session_id
		                        WHERE rs.message_id = m.id AND rs.session_id = ANY($2::bigint[]) AND `+openRequestRowSQL("m", "rs")+`
		                          AND (EXISTS (
		                                   SELECT 1 FROM thread_agent_grants grant_row
		                                   WHERE grant_row.thread_id = t.id
		                                     AND grant_row.agent_id = sender.agent_id
		                                     AND grant_row.revoked_at IS NULL
		                               )
		                               OR EXISTS (
		                                   SELECT 1 FROM availabilities av
		                                   WHERE av.agent_id = sender.agent_id
		                                     AND av.team_id = t.team_id
		                                     AND av.liaison_session_id = sender.id
		                                     AND av.revoked_at IS NULL
		                                     AND (av.expires_at IS NULL OR av.expires_at > now())
		                               ))
		                    )
		              )))
		ORDER BY m.id
	`, pass.MessageIDs, pass.FromSessions, pass.ToSession, pass.OwnerUserID); err != nil {
		return nil, fmt.Errorf("list the requests that session %d may take over: %w", pass.ToSession, err)
	}
	return requests, nil
}

func enterForRequests(ctx context.Context, querier Querier, crypto contentCrypto, messageIDs []int64, sessionID int64, now time.Time) error {
	type entry struct {
		threadID, first int64
		ownerUserID     *int64
		teamID          *int64
		session         string
	}
	if err := holdThreads(ctx, querier, `id IN (SELECT asked.thread_id FROM messages asked WHERE asked.id = ANY($1::bigint[]))`, messageIDs); err != nil {
		return err
	}
	var entries []entry
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var entered entry
		err := rows.Scan(&entered.threadID, &entered.first, &entered.ownerUserID, &entered.teamID, &entered.session)
		entries = append(entries, entered)
		return err
	}, `
		WITH entrant AS (
			SELECT s.id, s.agent_id, s.lineage_id, a.name || '@' || m.name || '#' || s.code AS address
			FROM sessions s JOIN agents a ON a.id = s.agent_id JOIN machines m ON m.id = a.machine_id
			WHERE s.id = $1
		), asked AS (
			SELECT thread_id, min(id) AS first_id FROM messages WHERE id = ANY($2::bigint[]) GROUP BY thread_id
		), entered AS (
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, added_by, reads_from)
			SELECT asked.thread_id, entrant.agent_id, entrant.id, 'member', `+enteredAtSQL("$3", "asked.thread_id")+`, NULL, asked.first_id
			FROM asked CROSS JOIN entrant
			WHERE NOT EXISTS (SELECT 1 FROM thread_participants already
			                  WHERE already.thread_id = asked.thread_id AND already.agent_id = entrant.agent_id
			                    AND (already.session_id IS NULL OR already.session_id = entrant.id))
			ON CONFLICT (thread_id, agent_id, COALESCE(session_id, 0)) DO NOTHING
			RETURNING thread_id, reads_from
		), granted AS (
			INSERT INTO thread_agent_grants (thread_id, agent_id, granted_by, granted_at)
			SELECT DISTINCT t.id, entrant.agent_id, st.owner_user_id, $3::timestamptz
			FROM entered CROSS JOIN entrant
			JOIN threads t ON t.id = entered.thread_id AND t.scope = 'team' AND t.team_id IS NOT NULL
			JOIN crew_threads ct ON ct.thread_id = t.id AND ct.plan_object = 'template'
			JOIN crews c ON c.id = ct.crew_id AND c.removed_at IS NULL
			JOIN structures st ON st.id = c.structure_id
			JOIN seat_holds h ON h.crew_id = ct.crew_id AND h.lineage_id = entrant.lineage_id AND h.ended_at IS NULL
			WHERE EXISTS (
				SELECT 1 FROM team_members tm
				JOIN teams team ON team.id = tm.team_id
				LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
				WHERE tm.team_id = t.team_id AND tm.user_id = st.owner_user_id
				  AND COALESCE(mb.role, 'member') <> 'guest'
			)
			ON CONFLICT (thread_id, agent_id) WHERE revoked_at IS NULL DO NOTHING
		)
		SELECT entered.thread_id, entered.reads_from, t.owner_user_id, t.team_id, entrant.address
		FROM entered JOIN threads t ON t.id = entered.thread_id CROSS JOIN entrant
		ORDER BY entered.thread_id
	`, sessionID, messageIDs, now); err != nil {
		return fmt.Errorf("enter session %d in the threads of its requests: %w", sessionID, err)
	}
	for _, entered := range entries {
		if _, err := querier.Exec(ctx, `
			INSERT INTO thread_receipts (session_id, thread_id, received_upto, received_at, mode) VALUES ($1, $2, $3, $4, 'push')
		`+upsertThreadReceiptConflictSQL, sessionID, entered.threadID, entered.first-1, now); err != nil {
			return fmt.Errorf("seed the receipt of session %d in thread %d: %w", sessionID, entered.threadID, err)
		}
		event, eventData, err := domain.EncodeEventFields(domain.JoinedEvent{
			Actor: domain.SystemEventActor(), Cause: domain.JoinCauseLaunch, Participant: entered.session, SessionID: sessionID,
		})
		if err != nil {
			return fmt.Errorf("encode the entry of session %d in thread %d: %w", sessionID, entered.threadID, err)
		}
		if _, err := insertLaunchSystemMessage(ctx, querier, crypto, entered.threadID, entered.ownerUserID, entered.teamID, "joined: "+entered.session, &event, event, eventData, now); err != nil {
			return err
		}
	}
	return openPastToApprovedSeats(ctx, querier, `tp.session_id = $1`, sessionID)
}
