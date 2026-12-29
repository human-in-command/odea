package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionThreadTeamRepository = (*SessionRepo)(nil)

func (r *SessionRepo) ListThreadTeamMembers(ctx context.Context, threadID int64) ([]domain.ThreadTeamMember, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, threadTeamMembersQuery(), threadID, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list thread team members: %w", err)
	}
	defer rows.Close()

	var out []domain.ThreadTeamMember
	for rows.Next() {
		var (
			member     domain.ThreadTeamMember
			parameters []byte
		)
		if err := rows.Scan(
			&member.SessionID, &member.AgentID, &member.RelaunchOf, &member.SuccessorID,
			&member.Open, &member.Launched, &parameters,
		); err != nil {
			return nil, fmt.Errorf("scan thread team member: %w", err)
		}
		if member.Level, err = readLaunchLevel(parameters); err != nil {
			return nil, fmt.Errorf("read the launch level of session %d: %w", member.SessionID, err)
		}
		out = append(out, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread team members: %w", err)
	}
	return out, nil
}

func readLaunchLevel(parameters []byte) (domain.CognitiveLevel, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(parameters), []byte("{")) {
		return "", nil
	}
	var launch struct {
		Level domain.CognitiveLevel `json:"level"`
	}
	if err := json.Unmarshal(parameters, &launch); err != nil {
		return "", fmt.Errorf("decode launch parameters: %w", err)
	}
	return launch.Level, nil
}

func threadTeamMembersQuery() string {
	return `
		WITH RECURSIVE team(sid) AS (
			SELECT s.id
			FROM actions a
			JOIN sessions s ON s.spawn_action_id = a.id
			WHERE a.type = $2
			  AND s.relaunch_of IS NULL
			  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.action_id = a.id)
			  AND (a.origin_thread_id = $1 OR a.launched_from_thread_id = $1)
			UNION
			SELECT c.id
			FROM team t
			CROSS JOIN LATERAL (
				SELECT r.id FROM sessions r WHERE r.relaunch_of = t.sid
				UNION ALL
				SELECT s.id
				FROM actions a
				JOIN sessions s ON s.spawn_action_id = a.id
				WHERE a.requester_session_id = t.sid AND a.type = $2 AND s.relaunch_of IS NULL
			) c
		), launchers(sid) AS (
			SELECT a.requester_session_id
			FROM team t
			JOIN sessions s ON s.id = t.sid AND s.relaunch_of IS NULL
			JOIN actions a ON a.id = s.spawn_action_id
			WHERE a.requester_session_id IS NOT NULL
			UNION
			SELECT s.id FROM launchers l JOIN sessions s ON s.relaunch_of = l.sid
		), everyone(sid, launched) AS (
			SELECT sid, TRUE FROM team
			UNION ALL
			SELECT sid, FALSE FROM launchers WHERE sid NOT IN (SELECT sid FROM team)
		)
		SELECT s.id, s.agent_id, s.relaunch_of,
		       (
		           SELECT h.successor_session_id
		           FROM handoffs h
		           WHERE h.session_id = s.id AND h.state = 'done' AND h.successor_session_id IS NOT NULL
		           ORDER BY h.id ASC
		           LIMIT 1
		       ),
		       live.open,
		       e.launched,
		       CASE WHEN live.open AND e.launched THEN sa.parameters END
		FROM everyone e
		JOIN sessions s ON s.id = e.sid
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		CROSS JOIN LATERAL (
			SELECT m.retired_at IS NULL AND (
				s.ended_at IS NULL
				OR EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state IN ('hibernated', 'launch'))
			) AS open
		) live
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		ORDER BY s.id ASC
	`
}
