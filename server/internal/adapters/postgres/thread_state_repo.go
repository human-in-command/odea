package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

var _ messagingports.ThreadStateRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListPendingRequestRecipients(ctx context.Context, threadID int64) ([]messagingports.PendingRecipientRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT m.id,
		       m.created_at,
		       m.content_key_id,
		       m.summary,
		       m.content,
		       a.agent_type,
		       a.name,
		       COALESCE(NULLIF(u.display_name, ''), u.login, ''),
		       mach.name,
		       COALESCE(s.code, ''),
		       COALESCE(s.role, ''),
		       rs.started_at IS NOT NULL AS in_progress
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN users u ON u.id = a.user_id
		JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN sessions s ON s.id = rs.session_id
		WHERE m.thread_id = $1
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY m.id ASC, rs.id ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list pending requests for thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var out []messagingports.PendingRecipientRow
	for rows.Next() {
		var (
			row              messagingports.PendingRecipientRow
			contentKeyID     *string
			summary          *string
			content          string
			agentType        string
			agentName        string
			humanDisplayName string
			machineName      string
			inProgress       bool
		)
		if err := rows.Scan(
			&row.RequestID,
			&row.CreatedAt,
			&contentKeyID,
			&summary,
			&content,
			&agentType,
			&agentName,
			&humanDisplayName,
			&machineName,
			&row.SessionCode,
			&row.SessionRole,
			&inProgress,
		); err != nil {
			return nil, fmt.Errorf("scan pending request for thread %d: %w", threadID, err)
		}
		if summary, err = r.crypto.openMessageOptText(threadID, "summary", contentKeyID, summary); err != nil {
			return nil, fmt.Errorf("decrypt pending request %d summary: %w", row.RequestID, err)
		}
		if content, err = r.crypto.openMessageText(threadID, "content", contentKeyID, content); err != nil {
			return nil, fmt.Errorf("decrypt pending request %d content: %w", row.RequestID, err)
		}
		row.Excerpt = domain.PendingRequestExcerpt(summary, content)
		row.Handle = domain.FormatAgentHandle(agentName, machineName, domain.IsHumanAgentType(agentType))
		row.DisplayName = agentName
		if domain.IsHumanAgentType(agentType) && humanDisplayName != "" {
			row.DisplayName = humanDisplayName
		} else if row.SessionRole != "" {
			row.DisplayName = row.SessionRole
		}
		row.State = apiv3.PendingRequestRecipientStatePending
		if inProgress {
			row.State = apiv3.PendingRequestRecipientStateInProgress
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending requests for thread %d: %w", threadID, err)
	}
	return out, nil
}

func (r *MessagingRepo) GetPendingEntryRequest(ctx context.Context, requestID int64) (messagingports.EntryRequestRow, error) {
	var row messagingports.EntryRequestRow
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT er.id, er.thread_id, er.agent_id, er.session_id, a.machine_id
		FROM entry_requests er
		JOIN agents a ON a.id = er.agent_id
		WHERE er.id = $1 AND er.resolved_at IS NULL
	`, requestID).Scan(&row.ID, &row.ThreadID, &row.AgentID, &row.SessionID, &row.MachineID)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, domain.ErrNotFound
	}
	if err != nil {
		return row, fmt.Errorf("load join request %d: %w", requestID, err)
	}
	return row, nil
}

func (r *MessagingRepo) IsAgentThreadParticipant(ctx context.Context, threadID, agentID int64) (bool, error) {
	var participates bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM thread_participants WHERE thread_id = $1 AND agent_id = $2)
	`, threadID, agentID).Scan(&participates); err != nil {
		return false, fmt.Errorf("check thread %d participation: %w", threadID, err)
	}
	return participates, nil
}

func (r *MessagingRepo) OpenThreadToTeam(ctx context.Context, threadID int64) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `UPDATE threads SET team_visibility = 'team' WHERE id = $1`, threadID); err != nil {
		return fmt.Errorf("open thread %d to team: %w", threadID, err)
	}
	return nil
}
