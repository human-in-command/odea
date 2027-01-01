package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type replayEntryRow struct {
	gesture domain.RecordedGesture
	named   domain.RecordedActor
}

func (reading *structureReplayReading) readOpenings(ctx context.Context) error {
	rows, err := collectReplay(ctx, reading.db, "openings", `
		SELECT t.id, t.created_at, t.created_by, COALESCE(t.created_session, 0),
		       COALESCE(named.agent_id, 0), COALESCE(named.session_id, 0)
		FROM threads t
		LEFT JOIN LATERAL (
			SELECT b.to_agent AS agent_id, b.to_session AS session_id
			FROM breadcrumbs b
			WHERE b.thread_id = t.id AND b.kind = 'invitation' AND b.created_at = t.created_at
			UNION
			SELECT p.agent_id, p.session_id
			FROM thread_participants p
			WHERE p.thread_id = t.id AND p.joined_at = t.created_at
		) named ON TRUE
		WHERE t.id = ANY($1::bigint[])
		ORDER BY t.id, named.agent_id, named.session_id
	`, func(row pgx.CollectableRow) (replayEntryRow, error) {
		opening := replayEntryRow{gesture: domain.RecordedGesture{Kind: domain.StructureGestureOpenThread}}
		gesture := &opening.gesture
		err := row.Scan(&gesture.Thread, &gesture.At, &gesture.By.Agent, &gesture.By.Session, &opening.named.Agent, &opening.named.Session)
		return opening, err
	}, reading.threads)
	if err != nil {
		return err
	}
	for _, row := range rows {
		last := len(reading.activity.Gestures) - 1
		if last < 0 || reading.activity.Gestures[last].Thread != row.gesture.Thread {
			reading.addGesture(row.gesture)
			last++
		}
		if row.named != (domain.RecordedActor{}) {
			opening := &reading.activity.Gestures[last]
			opening.Named = append(opening.Named, row.named)
		}
	}
	return nil
}

type replayEventRow struct {
	gesture   domain.RecordedGesture
	event     domain.MessageEvent
	cause     string
	session   int64
	confirmed bool
}

func (reading *structureReplayReading) readThreadEvents(ctx context.Context) error {
	rows, err := collectReplay(ctx, reading.db, "thread events", `
		SELECT m.thread_id, m.created_at, COALESCE(m.caused_by_agent, 0), COALESCE(m.caused_by_session, 0), m.event,
		       COALESCE(m.event_data->>'cause', ''), COALESCE(es.id, 0), COALESCE(m.event_data->>'confirmed', '') = 'true',
		       COALESCE(invited.agent_id, 0), COALESCE(invited.session_id, 0)
		FROM messages m
		LEFT JOIN sessions es ON es.id::text = m.event_data->>'session_id'
		LEFT JOIN LATERAL (
			SELECT found.agent_id, found.session_id
			FROM (
				SELECT b.to_agent AS agent_id, b.to_session AS session_id
				FROM breadcrumbs b
				WHERE b.thread_id = m.thread_id AND b.kind = 'invitation' AND b.created_at = m.created_at
				UNION ALL
				SELECT p.agent_id, p.session_id
				FROM pending_invitations p
				WHERE p.thread_id = m.thread_id AND p.created_at = m.created_at
			) found
			ORDER BY (found.session_id IS NOT DISTINCT FROM es.id) DESC, found.agent_id
			LIMIT 1
		) invited ON m.event = 'invited'
		WHERE m.thread_id = ANY($1::bigint[])
		  AND m.kind = 'system'
		  AND m.event IN ('invited', 'joined', 'left', 'removed', 'closed', 'closed_cold', 'closed_no_agent', 'reopened', 'renamed', 'goal')
		  AND m.created_at < $2
		ORDER BY m.id
	`, func(row pgx.CollectableRow) (read replayEventRow, err error) {
		gesture := &read.gesture
		err = row.Scan(&gesture.Thread, &gesture.At, &gesture.By.Agent, &gesture.By.Session, &read.event,
			&read.cause, &read.session, &read.confirmed, &gesture.Target.Agent, &gesture.Target.Session)
		return read, err
	}, reading.threads, reading.activity.Until)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if gesture, isGesture := row.asGesture(); isGesture {
			reading.addGesture(gesture)
		}
	}
	return nil
}

func (row replayEventRow) asGesture() (domain.RecordedGesture, bool) {
	gesture := row.gesture
	isRequested := row.cause == "" || row.cause == string(domain.InviteCauseRequested)
	switch row.event {
	case domain.MessageEventInvited, domain.MessageEventJoined:
		gesture.Kind = domain.StructureGestureEnterThread
		isSelf := row.event == domain.MessageEventJoined && isRequested
		if isSelf {
			gesture.Target = gesture.By
		}
		gesture.IsAutomatic = !isSelf && (!isRequested || (gesture.Target == (domain.RecordedActor{}) && row.session != 0))
		if gesture.IsAutomatic {
			gesture.Target = domain.RecordedActor{Session: row.session}
		}
		return gesture, !gesture.IsAutomatic || row.session != 0
	case domain.MessageEventLeft, domain.MessageEventRemoved:
		gesture.Kind = domain.StructureGestureLeaveThread
		isSelf := row.event == domain.MessageEventLeft || row.cause == string(domain.RemoveCauseLeftSelf)
		if isSelf {
			gesture.Target = gesture.By
		}
		return gesture, isSelf || isRequested
	case domain.MessageEventClosed, domain.MessageEventClosedCold, domain.MessageEventClosedNoAgent:
		gesture.Kind, gesture.IsAutomatic = domain.StructureGestureCloseThread, row.event != domain.MessageEventClosed
		return gesture, true
	case domain.MessageEventReopened:
		gesture.Kind = domain.StructureGestureReopenThread
		return gesture, true
	case domain.MessageEventRenamed, domain.MessageEventGoal:
		gesture.Kind = domain.StructureGestureRenameThread
		return gesture, !row.confirmed
	default:
		return gesture, false
	}
}

func (reading *structureReplayReading) readPresent(ctx context.Context) error {
	return reading.addGestures(ctx, "participants", `
		SELECT p.thread_id, p.joined_at, 0, 0, p.agent_id, COALESCE(p.session_id, 0)
		FROM thread_participants p
		JOIN threads t ON t.id = p.thread_id
		WHERE p.thread_id = ANY($1::bigint[]) AND p.joined_at > t.created_at AND p.joined_at < $2
		ORDER BY p.id
	`, domain.RecordedGesture{Kind: domain.StructureGestureEnterThread, IsAutomatic: true}, reading.threads, reading.activity.Until)
}

func (reading *structureReplayReading) readWakeups(ctx context.Context) error {
	return reading.addGestures(ctx, "wake-ups", `
		SELECT w.thread_id, w.set_at, w.set_by_agent, COALESCE(w.set_by_session, 0), 0, 0
		FROM wakeups w
		WHERE w.thread_id = ANY($1::bigint[]) AND w.set_at < $2
		ORDER BY w.id
	`, domain.RecordedGesture{Kind: domain.StructureGestureWake}, reading.threads, reading.activity.Until)
}

func (reading *structureReplayReading) readDocuments(ctx context.Context) error {
	return reading.addGestures(ctx, "documents", `
		SELECT m.thread_id, m.created_at, COALESCE(m.caused_by_agent, 0), COALESCE(m.caused_by_session, 0), person.id, 0
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		JOIN decks d ON d.id::text = m.event_data->>'document_id'
		JOIN LATERAL (
			SELECT a.id FROM agents a
			WHERE a.user_id = t.owner_user_id AND a.agent_type = 'human'
			ORDER BY a.id
			LIMIT 1
		) person ON TRUE
		WHERE m.thread_id = ANY($1::bigint[])
		  AND m.kind = 'system'
		  AND m.event = 'document'
		  AND m.event_data->>'action' = 'ready'
		  AND m.event_data->>'deck' = 'true'
		  AND d.audience = 'human'
		  AND (d.nature = 'decide' OR EXISTS (SELECT 1 FROM blocks b WHERE b.deck_id = d.id AND b.choices IS NOT NULL AND b.choices <> '[]'::jsonb))
		  AND m.created_at < $2
		ORDER BY m.id
	`, domain.RecordedGesture{Kind: domain.StructureGestureQuestionOwner}, reading.threads, reading.activity.Until)
}

func (reading *structureReplayReading) addGestures(ctx context.Context, what, query string, like domain.RecordedGesture, args ...any) error {
	gestures, err := collectReplay(ctx, reading.db, what, query, func(row pgx.CollectableRow) (domain.RecordedGesture, error) {
		gesture := like
		if err := row.Scan(&gesture.Thread, &gesture.At, &gesture.By.Agent, &gesture.By.Session, &gesture.Target.Agent, &gesture.Target.Session); err != nil {
			return domain.RecordedGesture{}, fmt.Errorf("scan a gesture: %w", err)
		}
		return gesture, nil
	}, args...)
	reading.activity.Gestures = append(reading.activity.Gestures, gestures...)
	return err
}
