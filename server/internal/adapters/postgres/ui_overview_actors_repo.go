package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIOverviewActorsRepository = (*UIRepo)(nil)

// ListOverviewHumans returns the human agents of userID and, in the same read, the
// threads each wrote in since windowStart, flagged when the agent still takes part.
func (r *UIRepo) ListOverviewHumans(ctx context.Context, userID int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewHumanRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT a.id, a.agent_type, a.name, m.name, COALESCE(NULLIF(a.repo, ''), 'aucun'), a.last_seen_at,
		       written.thread_id, COALESCE(written.cnt, 0), COALESCE(written.recent_cnt, 0),
		       EXISTS (SELECT 1 FROM thread_participants tp WHERE tp.agent_id = a.id AND tp.thread_id = written.thread_id)
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN LATERAL (
			SELECT thread_id,
			       COUNT(*) AS cnt,
			       COUNT(*) FILTER (WHERE created_at >= $3) AS recent_cnt
			FROM messages
			WHERE author_agent = a.id AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
			  AND created_at >= $2
			GROUP BY thread_id
		) written ON TRUE
		WHERE a.user_id = $1 AND a.agent_type = 'human'
		ORDER BY a.id ASC, written.thread_id ASC
	`, userID, windowStart, recentCutoff)
	if err != nil {
		return nil, fmt.Errorf("list overview humans: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewHumanRow
	for rows.Next() {
		var (
			human     uiports.UIOverviewHumanRow
			agentType string
			threadID  *int64
			thread    uiports.UIOverviewHumanThreadRow
		)
		if err := rows.Scan(&human.AgentID, &agentType, &human.Name, &human.Machine, &human.Repo, &human.LastSeen,
			&threadID, &thread.Count, &thread.Recent, &thread.Member); err != nil {
			return nil, fmt.Errorf("scan overview human: %w", err)
		}
		if len(out) == 0 || out[len(out)-1].AgentID != human.AgentID {
			human.Handle = domain.FormatAgentHandle(human.Name, human.Machine, agentType == domain.AgentTypeHuman)
			out = append(out, human)
		}
		if threadID != nil {
			thread.ThreadID = *threadID
			last := &out[len(out)-1]
			last.Threads = append(last.Threads, thread)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview humans: %w", err)
	}
	return out, nil
}

// ListOverviewActiveGuests returns active guest gateway rows in threads visible to userID,
// each with its messages in that thread since windowStart.
func (r *UIRepo) ListOverviewActiveGuests(ctx context.Context, userID int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewGuestRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT g.agent_id, a.name || '@' || m.name, a.name, m.name, g.name, g.thread_id,
		       a.last_seen_at, g.last_seen_at, g.previous_call_at, COALESCE(g.read_up_to, 0),
		       volume.cnt, volume.recent_cnt
		FROM gateways g
		JOIN agents a ON a.id = g.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN threads t ON t.id = g.thread_id
		CROSS JOIN LATERAL (
			SELECT COUNT(*) AS cnt,
			       COUNT(*) FILTER (WHERE msg.created_at >= $3) AS recent_cnt
			FROM messages msg
			WHERE msg.author_agent = g.agent_id AND msg.thread_id = g.thread_id
			  AND msg.kind <> 'system' AND msg.deleted_at IS NULL AND msg.archived_at IS NULL
			  AND msg.created_at >= $2
		) volume
		WHERE g.revoked_at IS NULL AND g.expires_at > now() AND g.activated_at IS NOT NULL
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY g.id ASC
	`, userID, windowStart, recentCutoff)
	if err != nil {
		return nil, fmt.Errorf("list overview active guests: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewGuestRow
	for rows.Next() {
		var row uiports.UIOverviewGuestRow
		if err := rows.Scan(
			&row.AgentID, &row.Handle, &row.Name, &row.Machine, &row.DisplayName, &row.ThreadID,
			&row.AgentLastSeenAt, &row.GatewayLastSeenAt, &row.PreviousCallAt, &row.ReadUpTo,
			&row.Messages, &row.Recent,
		); err != nil {
			return nil, fmt.Errorf("scan overview guest: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview guests: %w", err)
	}
	return out, nil
}
