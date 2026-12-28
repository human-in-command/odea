package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIQuestionsRepository      = (*UIRepo)(nil)
	_ uiports.QuestionReminderRepository = (*UIRepo)(nil)
)

// GetUIQuestionForAction loads a visible question message and its parent thread
// metadata for answer/close validation.
func (r *UIRepo) GetUIQuestionForAction(ctx context.Context, userID, requestID int64) (uiports.UIQuestionActionRow, error) {
	var row uiports.UIQuestionActionRow
	err := r.q(ctx).QueryRow(ctx, `
		SELECT m.thread_id, t.state, t.owner_user_id, t.team_id,
		       m.kind, m.answered_at, m.withdrawn_at, m.options
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		WHERE m.id = $2
		  AND m.deleted_at IS NULL
		  AND `+uiUserSeesThreadSQL,
		userID, requestID,
	).Scan(
		&row.ThreadID,
		&row.ThreadState,
		&row.ThreadOwnerUserID,
		&row.ThreadTeamID,
		&row.Kind,
		&row.AnsweredAt,
		&row.WithdrawnAt,
		&row.RawOptions,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIQuestionActionRow{}, domain.ErrNotFound
		}
		return uiports.UIQuestionActionRow{}, fmt.Errorf("get ui question %d: %w", requestID, err)
	}
	return row, nil
}

// ResolveHumanRecipientForRequest returns the human agent ID and handle
// addressed by requestID for userID, or domain.ErrNotFound if not addressed.
func (r *UIRepo) ResolveHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (int64, string, error) {
	var (
		agentID   int64
		agentName string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT a.id, a.name
		FROM request_statuses rs
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE rs.message_id = $1
		  AND a.agent_type = 'human'
		  AND COALESCE(a.user_id, m.owner_user_id) = $2
		ORDER BY rs.id ASC
		LIMIT 1
	`, requestID, userID).Scan(&agentID, &agentName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", domain.ErrNotFound
		}
		return 0, "", fmt.Errorf("resolve human recipient for request %d: %w", requestID, err)
	}
	return agentID, domain.FormatHumanHandle(agentName), nil
}

// AnswerUIQuestionTx atomically marks a question answered, resolves the human's
// request status, inserts the reply message, and updates thread activity.
func (r *UIRepo) AnswerUIQuestionTx(ctx context.Context, params uiports.AnswerUIQuestionTxParams) (int64, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("begin answer ui question tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	replyMsgID, resolved, err := answerQuestionInTx(ctx, tx, params, "", nil)
	if err != nil || resolved {
		return 0, resolved, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("commit answer ui question tx: %w", err)
	}
	return replyMsgID, false, nil
}

// answerQuestionInTx is the one write of an answer to a card, by the person or
// sent automatically. It reports true when the card no longer waits.
func answerQuestionInTx(ctx context.Context, tx pgx.Tx, params uiports.AnswerUIQuestionTxParams, event domain.MessageEvent, eventData []byte) (int64, bool, error) {
	updTag, err := tx.Exec(ctx, `
		UPDATE messages
		SET answer_options = $1, answer_text = $2, answered_at = $3, answered_by = $4
		WHERE id = $5 AND answered_at IS NULL AND withdrawn_at IS NULL
	`, params.OptionsJSON, params.AnswerText, params.Now, params.HumanAgentID, params.RequestID)
	if err != nil {
		return 0, false, fmt.Errorf("update answered message %d: %w", params.RequestID, err)
	}
	if updTag.RowsAffected() == 0 {
		return 0, true, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, params.RequestID); err != nil {
		return 0, false, fmt.Errorf("clear reminders of %d: %w", params.RequestID, err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE request_statuses
		SET done_at = $1, result = $2
		WHERE message_id = $3 AND agent_id = $4 AND done_at IS NULL
	`, params.Now, params.ResultSummary, params.RequestID, params.HumanAgentID); err != nil {
		return 0, false, fmt.Errorf("update request statuses %d: %w", params.RequestID, err)
	}

	var replyMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, reply_to, created_at, event, event_data)
		VALUES ($1, $2, $3, 'message', $4, $5, $6, $7, NULLIF($8, ''), $9)
		RETURNING id
	`, params.ThreadID, params.ThreadOwnerUserID, params.ThreadTeamID, params.HumanAgentID, params.MessageContent, params.RequestID, params.Now, string(event), eventData).Scan(&replyMsgID); err != nil {
		return 0, false, fmt.Errorf("insert answer reply message: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, replyMsgID, params.Now, params.ThreadID); err != nil {
		return 0, false, fmt.Errorf("update thread %d last activity: %w", params.ThreadID, err)
	}

	return replyMsgID, false, nil
}

// CloseUIQuestionTx atomically withdraws a question, resolves the human's
// request status, inserts a question_closed system message, and updates thread activity.
func (r *UIRepo) CloseUIQuestionTx(ctx context.Context, params uiports.CloseUIQuestionTxParams) (int64, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("begin close ui question tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	closeTag, err := tx.Exec(ctx, `
		UPDATE messages
		SET withdrawn_reason = $1, withdrawn_at = $2, withdrawn_by = $3
		WHERE id = $4 AND answered_at IS NULL AND withdrawn_at IS NULL
	`, params.Reason, params.Now, params.HumanAgentID, params.RequestID)
	if err != nil {
		return 0, false, fmt.Errorf("close question %d: %w", params.RequestID, err)
	}
	if closeTag.RowsAffected() == 0 {
		return 0, true, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, params.RequestID); err != nil {
		return 0, false, fmt.Errorf("clear reminders of %d: %w", params.RequestID, err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE request_statuses
		SET done_at = $1, result = $2
		WHERE message_id = $3 AND agent_id = $4 AND done_at IS NULL
	`, params.Now, params.Reason, params.RequestID, params.HumanAgentID); err != nil {
		return 0, false, fmt.Errorf("resolve request statuses %d: %w", params.RequestID, err)
	}

	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventQuestionClosed), params.EventDataJSON)
	var sysMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, caused_by_agent, content, event, event_data, created_at, silent)
		VALUES ($1, $2, $3, 'system', $4, $5, 'question_closed', $6, $7, $8)
		RETURNING id
	`, params.ThreadID, params.ThreadOwnerUserID, params.ThreadTeamID, params.HumanAgentID, params.SystemContent, params.EventDataJSON, params.Now, silent).Scan(&sysMsgID); err != nil {
		return 0, false, fmt.Errorf("insert question closed system message: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, sysMsgID, params.Now, params.ThreadID); err != nil {
		return 0, false, fmt.Errorf("update thread %d last activity: %w", params.ThreadID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("commit close ui question tx: %w", err)
	}
	return sysMsgID, false, nil
}

// SetQuestionReminderTx upserts the person's reminder on a question and writes one
// plain system line in the thread (kind 'system': never delivered to agents).
func (r *UIRepo) SetQuestionReminderTx(ctx context.Context, p uiports.SetQuestionReminderParams) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin set question reminder tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO question_reminders (message_id, user_id, remind_at, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (message_id, user_id) DO UPDATE SET remind_at = EXCLUDED.remind_at
	`, p.RequestID, p.UserID, p.RemindAt, p.Now); err != nil {
		return 0, fmt.Errorf("upsert reminder on %d: %w", p.RequestID, err)
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventQuestionReminder), p.EventDataJSON)
	var sysMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, caused_by_agent, content, event, event_data, created_at, silent)
		VALUES ($1, $2, $3, 'system', $4, $5, 'question_reminder', $6, $7, $8)
		RETURNING id
	`, p.ThreadID, p.ThreadOwnerUserID, p.ThreadTeamID, p.HumanAgentID, p.SystemContent, p.EventDataJSON, p.Now, silent).Scan(&sysMsgID); err != nil {
		return 0, fmt.Errorf("insert reminder system message: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, sysMsgID, p.Now, p.ThreadID); err != nil {
		return 0, fmt.Errorf("update thread %d last activity: %w", p.ThreadID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit set question reminder: %w", err)
	}
	return sysMsgID, nil
}
