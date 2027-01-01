package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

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
	gesture domain.RecordedGesture
	event   domain.MessageEvent
	facts   replayEventFacts
}

type replayEventFacts struct {
	Cause     string `json:"cause"`
	SessionID int64  `json:"session_id"`
	Confirmed bool   `json:"confirmed"`
}

type replayDocumentFacts struct {
	Action     domain.DocumentAction `json:"action"`
	IsDeck     bool                  `json:"deck"`
	DocumentID int64                 `json:"document_id"`
}

func readReplayFacts[T any](eventData []byte) (facts T, err error) {
	if len(eventData) == 0 {
		return facts, nil
	}
	if err := json.Unmarshal(eventData, &facts); err != nil {
		return facts, fmt.Errorf("decode the data of an event: %w", err)
	}
	return facts, nil
}

func (reading *structureReplayReading) readThreadEvents(ctx context.Context) error {
	rows, err := collectReplay(ctx, reading.db, "thread events", `
		SELECT m.thread_id, m.created_at, COALESCE(m.caused_by_agent, 0), COALESCE(m.caused_by_session, 0), m.event, m.event_data,
		       COALESCE(invited.agents, '{}'), COALESCE(invited.sessions, '{}')
		FROM messages m
		LEFT JOIN LATERAL (
			SELECT array_agg(found.agent_id ORDER BY found.agent_id, found.session_id) AS agents,
			       array_agg(COALESCE(found.session_id, 0) ORDER BY found.agent_id, found.session_id) AS sessions
			FROM (
				SELECT b.to_agent AS agent_id, b.to_session AS session_id
				FROM breadcrumbs b
				WHERE b.thread_id = m.thread_id AND b.kind = 'invitation' AND b.created_at = m.created_at
				UNION ALL
				SELECT p.agent_id, p.session_id
				FROM pending_invitations p
				WHERE p.thread_id = m.thread_id AND p.created_at = m.created_at
			) found
		) invited ON m.event = 'invited'
		WHERE m.thread_id = ANY($1::bigint[])
		  AND m.kind = 'system'
		  AND m.event IN ('invited', 'joined', 'left', 'removed', 'closed', 'closed_cold', 'closed_no_agent', 'reopened', 'renamed', 'goal')
		  AND m.created_at < $2
		ORDER BY m.id
	`, func(row pgx.CollectableRow) (read replayEventRow, err error) {
		var (
			eventData        []byte
			agents, sessions []int64
		)
		gesture := &read.gesture
		if err := row.Scan(&gesture.Thread, &gesture.At, &gesture.By.Agent, &gesture.By.Session, &read.event,
			&eventData, &agents, &sessions); err != nil {
			return read, fmt.Errorf("scan an event: %w", err)
		}
		if read.facts, err = readReplayFacts[replayEventFacts](eventData); err != nil || len(agents) == 0 {
			return read, err
		}
		invited := max(slices.Index(sessions, read.facts.SessionID), 0)
		gesture.Target = domain.RecordedActor{Agent: agents[invited], Session: sessions[invited]}
		return read, nil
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
	isRequested := row.facts.Cause == "" || row.facts.Cause == string(domain.InviteCauseRequested)
	switch row.event {
	case domain.MessageEventInvited, domain.MessageEventJoined:
		gesture.Kind = domain.StructureGestureEnterThread
		isSelf := row.event == domain.MessageEventJoined && isRequested
		if isSelf {
			gesture.Target = gesture.By
		}
		gesture.IsAutomatic = !isSelf && (!isRequested || (gesture.Target == (domain.RecordedActor{}) && row.facts.SessionID != 0))
		if gesture.IsAutomatic {
			gesture.Target = domain.RecordedActor{Session: row.facts.SessionID}
		}
		return gesture, !gesture.IsAutomatic || row.facts.SessionID != 0
	case domain.MessageEventLeft, domain.MessageEventRemoved:
		gesture.Kind = domain.StructureGestureLeaveThread
		isSelf := row.event == domain.MessageEventLeft || row.facts.Cause == string(domain.RemoveCauseLeftSelf)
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
		return gesture, !row.facts.Confirmed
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

type replayDocumentRow struct {
	gesture domain.RecordedGesture
	facts   replayDocumentFacts
}

func (reading *structureReplayReading) readDocuments(ctx context.Context) error {
	rows, err := collectReplay(ctx, reading.db, "documents", `
		SELECT m.thread_id, m.created_at, COALESCE(m.caused_by_agent, 0), COALESCE(m.caused_by_session, 0), person.id, m.event_data
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		JOIN LATERAL (
			SELECT a.id FROM agents a
			WHERE a.user_id = t.owner_user_id AND a.agent_type = 'human'
			ORDER BY a.id
			LIMIT 1
		) person ON TRUE
		WHERE m.thread_id = ANY($1::bigint[]) AND m.kind = 'system' AND m.event = 'document' AND m.created_at < $2
		ORDER BY m.id
	`, func(row pgx.CollectableRow) (read replayDocumentRow, err error) {
		var eventData []byte
		gesture := &read.gesture
		gesture.Kind = domain.StructureGestureQuestionOwner
		if err := row.Scan(&gesture.Thread, &gesture.At, &gesture.By.Agent, &gesture.By.Session, &gesture.Target.Agent, &eventData); err != nil {
			return read, fmt.Errorf("scan a document: %w", err)
		}
		read.facts, err = readReplayFacts[replayDocumentFacts](eventData)
		return read, err
	}, reading.threads, reading.activity.Until)
	if err != nil {
		return err
	}
	var delivered []int64
	for _, row := range rows {
		delivered = append(delivered, row.facts.DocumentID)
	}
	asking, err := collectReplay(ctx, reading.db, "documents that ask for a choice", `
		SELECT d.id
		FROM decks d
		WHERE d.id = ANY($1::bigint[])
		  AND d.audience = 'human'
		  AND (d.nature = 'decide' OR EXISTS (SELECT 1 FROM blocks b WHERE b.deck_id = d.id AND b.choices IS NOT NULL AND b.choices <> '[]'::jsonb))
	`, pgx.RowTo[int64], delivered)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.facts.IsDeck && row.facts.Action == domain.DocumentActionReady && slices.Contains(asking, row.facts.DocumentID) {
			reading.addGesture(row.gesture)
		}
	}
	return nil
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
