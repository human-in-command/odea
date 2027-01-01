package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type replayLaunchRow struct {
	gesture   domain.RecordedGesture
	isHandoff bool
}

func (reading *structureReplayReading) readLaunches(ctx context.Context) error {
	launches, err := collectReplay(ctx, reading.db, "launches", `
		WITH RECURSIVE chain AS (
			SELECT a.id AS root_id, a.id
			FROM actions a
			WHERE a.type = $1
			  AND a.requester_session_id IS NOT NULL
			  AND a.parent_action_id IS NULL
			  AND a.requested_at >= $2 AND a.requested_at < $3
			  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.action_id = a.id)
			UNION ALL
			SELECT c.root_id, a.id
			FROM chain c
			JOIN actions a ON a.parent_action_id = c.id AND a.type = $1
		)
		SELECT root.requested_at, COALESCE(root.origin_thread_id, 0), COALESCE(root.requester_agent_id, 0), root.requester_session_id,
		       `+replayKeysSQL("root.parameters", replayLaunchKeys)+`,
		       COALESCE((
		           SELECT COALESCE(a.result_session_id, s.id)
		           FROM chain c
		           JOIN actions a ON a.id = c.id
		           LEFT JOIN sessions s ON s.spawn_action_id = a.id
		           WHERE c.root_id = root.id AND COALESCE(a.result_session_id, s.id) IS NOT NULL
		           ORDER BY a.id DESC
		           LIMIT 1
		       ), 0)
		FROM actions root
		WHERE root.id IN (SELECT root_id FROM chain)
		ORDER BY root.id
	`, func(row pgx.CollectableRow) (replayLaunchRow, error) {
		launch := replayLaunchRow{gesture: domain.RecordedGesture{Kind: domain.StructureGestureLaunchSession}}
		gesture := &launch.gesture
		var parameters []byte
		if err := row.Scan(&gesture.At, &gesture.Thread, &gesture.By.Agent, &gesture.By.Session, &parameters, &gesture.Target.Session); err != nil {
			return replayLaunchRow{}, fmt.Errorf("scan a launch: %w", err)
		}
		asked, err := readReplayLaunch(parameters)
		gesture.Level, launch.isHandoff = asked.level, asked.HandoffID != 0
		return launch, err
	}, domain.ActionTypeSessionSpawn, reading.activity.Since, reading.activity.Until)
	if err != nil {
		return err
	}
	for _, launch := range launches {
		if !launch.isHandoff {
			reading.addGesture(launch.gesture)
		}
	}
	return nil
}

type replayLevelRow struct {
	gesture   domain.RecordedGesture
	successor int64
	reasoning string
}

func (reading *structureReplayReading) readHandoffs(ctx context.Context) error {
	return reading.readLevelChanges(ctx, "handoffs", `
		SELECT h.requested_at, COALESCE(h.requester_agent_id, 0), COALESCE(h.requester_session_id, 0), h.requester_kind <> 'agent',
		       h.agent_id, h.session_id, h.successor_session_id, NULL::jsonb
		FROM handoffs h
		WHERE h.state = 'done'
		  AND h.successor_session_id IS NOT NULL
		  AND h.trigger_kind = 'manual'
		  AND NOT h.credit_switch
		  AND h.requested_at < $1
		ORDER BY h.id
	`, reading.activity.Until)
}

func (reading *structureReplayReading) readEfforts(ctx context.Context) error {
	return reading.readLevelChanges(ctx, "effort changes", `
		SELECT a.requested_at, COALESCE(a.requester_agent_id, 0), COALESCE(a.requester_session_id, 0), a.requester_kind <> 'agent',
		       s.agent_id, s.id, 0, `+replayKeysSQL("a.parameters", replayLaunchKeys)+`
		FROM actions a
		JOIN sessions s ON s.id = a.target_session_id
		WHERE a.type = $2
		  AND a.state = 'done'
		  AND a.requested_at < $1
		ORDER BY a.id
	`, reading.activity.Until, domain.ActionTypeSessionEffortSet)
}

func (reading *structureReplayReading) readLevelChanges(ctx context.Context, what, query string, args ...any) error {
	rows, err := collectReplay(ctx, reading.db, what, query, func(row pgx.CollectableRow) (replayLevelRow, error) {
		change := replayLevelRow{gesture: domain.RecordedGesture{Kind: domain.StructureGestureChangeLevel}}
		gesture := &change.gesture
		var parameters []byte
		if err := row.Scan(&gesture.At, &gesture.By.Agent, &gesture.By.Session, &gesture.IsAutomatic,
			&gesture.Target.Agent, &gesture.Target.Session, &change.successor, &parameters); err != nil {
			return replayLevelRow{}, fmt.Errorf("scan a level change: %w", err)
		}
		asked, err := readReplayLaunch(parameters)
		change.reasoning = asked.Reasoning
		return change, err
	}, args...)
	if err != nil {
		return err
	}
	for _, row := range rows {
		gesture := row.gesture
		gesture.Level = reading.sessions[row.successor].session.Level
		if row.successor == 0 && row.reasoning != "" {
			gesture.Level = reading.sessions[gesture.Target.Session].levelAt(row.reasoning, "")
		}
		if gesture.Level != "" {
			reading.addGesture(gesture)
		}
	}
	return nil
}

type replayRequestRow struct {
	request     domain.RecordedRequest
	isForPerson bool
	isWithdrawn bool
}

func (reading *structureReplayReading) readRequests(ctx context.Context) error {
	rows, err := collectReplay(ctx, reading.db, "requests", `
		SELECT m.thread_id, m.created_at, m.author_agent, COALESCE(m.author_session, 0), rs.agent_id, COALESCE(rs.session_id, 0),
		       CASE
		           WHEN asked.agent_type = 'human'
		           THEN COALESCE(rs.answered_at, CASE WHEN m.answer_mode = 'any' THEN m.answered_at END)
		           WHEN rs.closed_at IS NULL THEN rs.done_at
		       END,
		       EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = m.id AND aa.status = 'sent'),
		       asked.agent_type = 'human', m.withdrawn_at IS NOT NULL
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents asked ON asked.id = rs.agent_id
		WHERE m.thread_id = ANY($1::bigint[]) AND m.kind = 'request' AND m.created_at < $2
		ORDER BY m.id, rs.id
	`, func(row pgx.CollectableRow) (read replayRequestRow, err error) {
		request := &read.request
		err = row.Scan(&request.Thread, &request.AskedAt, &request.By.Agent, &request.By.Session, &request.Asked.Agent, &request.Asked.Session,
			&request.AnsweredAt, &request.IsAutomatic, &read.isForPerson, &read.isWithdrawn)
		return read, err
	}, reading.threads, reading.activity.Until)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !row.isWithdrawn {
			reading.activity.Requests = append(reading.activity.Requests, row.request)
		}
		if row.isForPerson {
			reading.addGesture(domain.RecordedGesture{
				At: row.request.AskedAt, Kind: domain.StructureGestureQuestionOwner, Thread: row.request.Thread,
				By: row.request.By, Target: row.request.Asked,
			})
		}
	}
	return nil
}
