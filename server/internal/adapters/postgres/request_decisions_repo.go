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

var (
	_ messagingports.RequestDetailRepository   = (*MessagingRepo)(nil)
	_ messagingports.ThreadDecisionsRepository = (*MessagingRepo)(nil)
)

func (r *MessagingRepo) GetRequestDetailRow(ctx context.Context, messageID int64) (messagingports.RequestDetailRow, error) {
	var (
		q            messagingports.RequestDetailRow
		threadKeyID  *string
		answerMode   string
		urgency      string
		contentKeyID *string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT m.thread_id, t.subject, t.content_key_id, m.content, m.summary, m.options, m.recommended,
		       m.answer_mode, m.urgency, m.expires_at, m.expired_at,
		       m.answer_options, m.answer_text, m.answered_at, aa.name, am.name,
		       m.withdrawn_reason, m.withdrawn_at, m.created_at,
		       au.name, aum.name,
		       au.agent_type, aus.code, aus.role,
		       aa.agent_type, ans.code, ans.role,
		       COALESCE(au.id, 0), COALESCE(aa.id, 0),
		       m.confidences, COALESCE(m.stakes, ''),
		       EXISTS (SELECT 1 FROM auto_answers ans_auto WHERE ans_auto.message_id = m.id AND ans_auto.status IN ('sent', 'corrected')),
		       m.content_key_id
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		LEFT JOIN agents au ON au.id = m.author_agent
		LEFT JOIN machines aum ON aum.id = au.machine_id
		LEFT JOIN sessions aus ON aus.id = m.author_session
		LEFT JOIN agents aa ON aa.id = m.answered_by
		LEFT JOIN machines am ON am.id = aa.machine_id
		LEFT JOIN LATERAL (
			SELECT s.code, s.role
			FROM request_statuses rs
			JOIN sessions s ON s.id = rs.session_id
			WHERE rs.message_id = m.id AND rs.agent_id = m.answered_by
			ORDER BY rs.done_at DESC NULLS LAST, rs.id DESC
			LIMIT 1
		) ans ON TRUE
		WHERE m.id = $1 AND m.kind = 'request' AND m.deleted_at IS NULL
	`, messageID).Scan(
		&q.ThreadID, &q.ThreadSubject, &threadKeyID, &q.Content, &q.Summary, &q.OptionsRaw, &q.Recommended,
		&answerMode, &urgency, &q.ExpiresAt, &q.ExpiredAt,
		&q.AnswerOptsRaw, &q.AnswerText, &q.AnsweredAt, &q.AnsweredByName, &q.AnsweredByMach,
		&q.WithdrawnReason, &q.WithdrawnAt, &q.CreatedAt,
		&q.AuthorName, &q.AuthorMach,
		&q.AuthorType, &q.AuthorCode, &q.AuthorRole,
		&q.AnsweredByType, &q.AnsweredByCode, &q.AnsweredByRole,
		&q.AuthorID, &q.AnsweredByID,
		&q.ConfidencesRaw, &q.Stakes, &q.IsAutomaticAnswer,
		&contentKeyID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, domain.ErrNotFound
	}
	if err != nil {
		return q, fmt.Errorf("load request %d: %w", messageID, err)
	}
	q.AnswerMode = apiv3.QuestionAnswerMode(answerMode).Effective()
	q.Urgency = apiv3.QuestionUrgency(urgency)
	if q.ThreadSubject, err = r.crypto.readThreadText(q.ThreadID, "subject", threadKeyID, q.ThreadSubject); err != nil {
		return q, fmt.Errorf("open thread %d subject: %w", q.ThreadID, err)
	}
	if q.Content, err = r.crypto.openMessageText(q.ThreadID, "content", contentKeyID, q.Content); err != nil {
		return q, err
	}
	if q.Summary, err = r.crypto.openMessageOptText(q.ThreadID, "summary", contentKeyID, q.Summary); err != nil {
		return q, err
	}
	if q.OptionsRaw, err = r.crypto.openMessageJSON(q.ThreadID, "options", contentKeyID, q.OptionsRaw); err != nil {
		return q, err
	}
	if q.AnswerText, err = r.crypto.openMessageOptText(q.ThreadID, "answer_text", contentKeyID, q.AnswerText); err != nil {
		return q, err
	}
	if q.WithdrawnReason, err = r.crypto.openMessageOptText(q.ThreadID, "withdrawn_reason", contentKeyID, q.WithdrawnReason); err != nil {
		return q, err
	}
	return q, nil
}

func (r *MessagingRepo) GetRequestParticipantReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error) {
	var readsFrom int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT COALESCE(MIN(reads_from), 0)
		FROM thread_participants
		WHERE thread_id = $1 AND agent_id = $2
		  AND (session_id IS NULL OR session_id = $3)
	`, threadID, agentID, sessionID).Scan(&readsFrom)
	return readsFrom, err
}

func (r *MessagingRepo) ListRequestStatusRows(ctx context.Context, messageID int64) ([]messagingports.RequestStatusRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT msg.thread_id, rs.received_at, rs.started_at, rs.done_at, rs.closed_at, COALESCE(rs.closed_cause, ''),
		       rs.eta_minutes, rs.result,
		       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.left_at,
		       a.name, m.name, COALESCE(rsess.code, ''), rs.agent_id,
		       a.agent_type, COALESCE(a.user_id, m.owner_user_id),
		       COALESCE(NULLIF(u.display_name, ''), u.login, a.name)
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents a ON a.id = rs.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions rsess ON rsess.id = rs.session_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, m.owner_user_id)
		WHERE rs.message_id = $1
		ORDER BY rs.id ASC
	`, messageID)
	if err != nil {
		return nil, fmt.Errorf("load request statuses %d: %w", messageID, err)
	}
	defer rows.Close()

	var out []messagingports.RequestStatusRaw
	for rows.Next() {
		var (
			threadID int64
			keyID    *string
			row      messagingports.RequestStatusRaw
		)
		if err := rows.Scan(
			&threadID, &row.ReceivedAt, &row.StartedAt, &row.DoneAt, &row.ClosedAt, &row.ClosedCause,
			&row.EtaMinutes, &row.Result,
			&row.AnswerOptionsRaw, &row.AnswerText, &keyID, &row.AnsweredAt, &row.LeftAt,
			&row.Name, &row.Mach, &row.Code, &row.AgentID,
			&row.AgentType, &row.UserID, &row.DisplayName,
		); err != nil {
			return nil, fmt.Errorf("scan request status: %w", err)
		}
		if row.Result, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, row.Result); err != nil {
			return nil, fmt.Errorf("open request status result: %w", err)
		}
		if row.AnswerText, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), keyID, row.AnswerText); err != nil {
			return nil, fmt.Errorf("open request status answer_text: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *MessagingRepo) CountThreadDecisions(ctx context.Context, threadID int64) (int, error) {
	var total int
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT COUNT(*) FROM decisions WHERE thread_id = $1`, threadID).Scan(&total); err != nil {
		return 0, fmt.Errorf("count decisions for thread %d: %w", threadID, err)
	}
	return total, nil
}

func (r *MessagingRepo) ListThreadDecisionRows(ctx context.Context, threadID, afterID int64, limitPlusOne int) ([]messagingports.ThreadDecisionRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT d.id, d.thread_id, d.kind, d.text, d.content_key_id, d.said_by_human, d.message_id, d.created_at,
		       a.name, CASE WHEN a.agent_type = 'human' THEN 'odea' ELSE m.name END, a.agent_type, COALESCE(s.code, ''),
		       sa.name, CASE WHEN sa.agent_type = 'human' THEN 'odea' ELSE sm.name END, COALESCE(a.id, 0), COALESCE(sa.id, 0),
		       `+automaticAnswerSQL("d.message_id")+`
		FROM decisions d
		LEFT JOIN agents a ON a.id = d.author_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = d.session_id
		LEFT JOIN agents sa ON sa.id = d.said_by_agent
		LEFT JOIN machines sm ON sm.id = sa.machine_id
		WHERE d.thread_id = $1
		  AND ($2::bigint = 0 OR d.id > $2::bigint)
		ORDER BY d.id ASC
		LIMIT $3
	`, threadID, afterID, limitPlusOne)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadDecisionRaw
	for rows.Next() {
		var (
			row        messagingports.ThreadDecisionRaw
			keyID      *string
			authorType *string
		)
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.Kind, &row.Text, &keyID, &row.SaidByHuman, &row.MessageID, &row.CreatedAt,
			&row.AuthorName, &row.AuthorMachine, &authorType, &row.SessionCode,
			&row.SaidByName, &row.SaidByMachine, &row.AuthorID, &row.SaidByID,
			&row.CitesAutomaticAnswer,
		); err != nil {
			continue
		}
		if row.Text, err = r.crypto.readContentText(domain.ThreadContentScope("decisions", "text", row.ThreadID), keyID, row.Text); err != nil {
			return nil, fmt.Errorf("open decision %d text: %w", row.ID, err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// RecentThreadDecisionsCursor implements ThreadDecisionsRepository: the id of
// the line just before the recent latest ones.
func (r *MessagingRepo) RecentThreadDecisionsCursor(ctx context.Context, threadID int64, recent int) (int64, error) {
	var id int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT id FROM decisions WHERE thread_id = $1
		ORDER BY id DESC OFFSET $2 LIMIT 1`, threadID, recent).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find the latest register lines of thread %d: %w", threadID, err)
	}
	return id, nil
}
