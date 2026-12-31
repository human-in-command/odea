package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var (
	_ uiports.UIQuestionsRepository      = (*UIRepo)(nil)
	_ uiports.QuestionReminderRepository = (*UIRepo)(nil)
)

// GetUIQuestionForAction loads a visible question message and its parent thread
// metadata for answer/close validation.
func (r *UIRepo) GetUIQuestionForAction(ctx context.Context, userID, requestID int64) (uiports.UIQuestionActionRow, error) {
	var (
		row          uiports.UIQuestionActionRow
		answerMode   string
		contentKeyID *string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT m.thread_id, t.state, t.owner_user_id, t.team_id,
		       m.kind, m.answer_mode, m.answered_at, m.withdrawn_at, m.options, m.content_key_id, m.expires_at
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
		&answerMode,
		&row.AnsweredAt,
		&row.WithdrawnAt,
		&row.RawOptions,
		&contentKeyID,
		&row.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIQuestionActionRow{}, domain.ErrNotFound
		}
		return uiports.UIQuestionActionRow{}, fmt.Errorf("get ui question %d: %w", requestID, err)
	}
	row.AnswerMode = apiv3.QuestionAnswerMode(answerMode).Effective()
	if row.RawOptions, err = r.crypto.openMessageJSON(row.ThreadID, "options", contentKeyID, row.RawOptions); err != nil {
		return uiports.UIQuestionActionRow{}, err
	}
	return row, nil
}

// ResolveHumanRecipientForRequest returns the human agent ID and handle
// addressed by requestID for userID, or domain.ErrNotFound if not addressed.
func (r *UIRepo) ResolveHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (int64, string, error) {
	fact, err := r.GetHumanRecipientForRequest(ctx, userID, requestID)
	if err != nil {
		return 0, "", err
	}
	if fact.LeftAt != nil {
		return 0, "", domain.ErrNotFound
	}
	return fact.AgentID, domain.FormatHumanHandle(fact.AgentName), nil
}

func (r *UIRepo) GetHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (domain.QuestionRecipientFact, error) {
	var (
		threadID   int64
		fact       domain.QuestionRecipientFact
		resultPtr  *string
		ansOptsRaw []byte
		ansTextPtr *string
		keyID      *string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT msg.thread_id, a.id, COALESCE(a.user_id, m.owner_user_id),
		       a.name, COALESCE(NULLIF(u.display_name, ''), u.login, a.name),
		       a.agent_type, rs.done_at, rs.result,
		       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.left_at
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, m.owner_user_id)
		WHERE rs.message_id = $1
		  AND a.agent_type = 'human'
		  AND COALESCE(a.user_id, m.owner_user_id) = $2
		ORDER BY rs.id ASC
		LIMIT 1
	`, requestID, userID).Scan(
		&threadID, &fact.AgentID, &fact.UserID,
		&fact.AgentName, &fact.DisplayName,
		&fact.AgentType, &fact.DoneAt, &resultPtr,
		&ansOptsRaw, &ansTextPtr, &keyID, &fact.AnsweredAt, &fact.LeftAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.QuestionRecipientFact{}, domain.ErrNotFound
		}
		return domain.QuestionRecipientFact{}, fmt.Errorf("get human recipient for request %d: %w", requestID, err)
	}
	if fact.Result, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, resultPtr); err != nil {
		return domain.QuestionRecipientFact{}, fmt.Errorf("open request %d result: %w", requestID, err)
	}
	if fact.AnswerText, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "answer_text", threadID), keyID, ansTextPtr); err != nil {
		return domain.QuestionRecipientFact{}, fmt.Errorf("open request %d answer_text: %w", requestID, err)
	}
	if opts, decodeErr := decodeCardInts(ansOptsRaw); decodeErr == nil {
		fact.AnswerOptions = opts
	}
	return fact, nil
}

// AnswerUIQuestionTx records a person's answer, settles when done, and posts the reply.
func (r *UIRepo) AnswerUIQuestionTx(ctx context.Context, params uiports.AnswerUIQuestionTxParams) (uiports.AnswerUIQuestionOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uiports.AnswerUIQuestionOutcome{}, fmt.Errorf("begin answer ui question tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	outcome, err := answerQuestionInTx(ctx, tx, params, "", nil, r.crypto)
	if err != nil || outcome.AlreadyResolved || outcome.NotRecipient {
		return outcome, err
	}
	if err := tx.Commit(ctx); err != nil {
		return uiports.AnswerUIQuestionOutcome{}, fmt.Errorf("commit answer ui question tx: %w", err)
	}
	return outcome, nil
}

// answerQuestionInTx writes a person's or automatic answer under row locks.
func answerQuestionInTx(ctx context.Context, tx pgx.Tx, params uiports.AnswerUIQuestionTxParams, event domain.MessageEvent, eventData []byte, enc contentCrypto) (uiports.AnswerUIQuestionOutcome, error) {
	var (
		modeStr     string
		answeredAt  *time.Time
		withdrawnAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT answer_mode, answered_at, withdrawn_at
		FROM messages
		WHERE id = $1 AND kind = 'request' AND deleted_at IS NULL
		FOR UPDATE
	`, params.RequestID).Scan(&modeStr, &answeredAt, &withdrawnAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.AnswerUIQuestionOutcome{AlreadyResolved: true}, nil
		}
		return uiports.AnswerUIQuestionOutcome{}, fmt.Errorf("lock question %d: %w", params.RequestID, err)
	}
	mode := apiv3.QuestionAnswerMode(modeStr).Effective()
	if withdrawnAt != nil || answeredAt != nil {
		return uiports.AnswerUIQuestionOutcome{AlreadyResolved: true}, nil
	}

	statusID, recCheck, err := lockHumanRecipientStatusInTx(ctx, tx, params.RequestID, params.HumanAgentID)
	if err != nil || recCheck.NotRecipient || recCheck.AlreadyResolved {
		return recCheck, err
	}

	resultSummary := params.ResultSummary
	sealedStatus, err := enc.sealRequestStatusFields(params.ThreadID, &resultSummary, params.AnswerText)
	if err != nil {
		return uiports.AnswerUIQuestionOutcome{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE request_statuses
		SET done_at = $1, result = $2, answer_options = $3, answer_text = $4, content_key_id = $5, answered_at = $1
		WHERE id = $6 AND done_at IS NULL AND closed_at IS NULL AND left_at IS NULL
	`, params.Now, sealedStatus.result, params.OptionsJSON, sealedStatus.answerText, sealedStatus.keyID, statusID); err != nil {
		return uiports.AnswerUIQuestionOutcome{}, fmt.Errorf("update request status %d: %w", statusID, err)
	}

	if err := clearQuestionRemindersOnAnswerInTx(ctx, tx, mode, params.RequestID, params.UserID); err != nil {
		return uiports.AnswerUIQuestionOutcome{}, err
	}

	settled, err := settleQuestionOnAnswerInTx(ctx, tx, mode, params, enc)
	if err != nil {
		return uiports.AnswerUIQuestionOutcome{}, err
	}

	replyMsgID, err := insertAnswerReplyInTx(ctx, tx, params, event, eventData, enc)
	if err != nil {
		return uiports.AnswerUIQuestionOutcome{}, err
	}

	states, err := loadQuestionAnswerStates(ctx, tx, []int64{params.RequestID}, true, enc)
	if err != nil {
		return uiports.AnswerUIQuestionOutcome{}, err
	}
	return uiports.AnswerUIQuestionOutcome{
		ReplyMessageID: replyMsgID,
		Settled:        settled,
		AnswerState:    states[params.RequestID],
	}, nil
}

func lockHumanRecipientStatusInTx(ctx context.Context, tx pgx.Tx, requestID, humanAgentID int64) (int64, uiports.AnswerUIQuestionOutcome, error) {
	var (
		statusID   int64
		doneAt     *time.Time
		closedAt   *time.Time
		answeredAt *time.Time
		leftAt     *time.Time
		agentType  string
	)
	err := tx.QueryRow(ctx, `
		SELECT rs.id, rs.done_at, rs.closed_at, rs.answered_at, rs.left_at, a.agent_type
		FROM request_statuses rs
		JOIN agents a ON a.id = rs.agent_id
		WHERE rs.message_id = $1 AND rs.agent_id = $2
		ORDER BY rs.id ASC
		LIMIT 1
		FOR UPDATE OF rs
	`, requestID, humanAgentID).Scan(&statusID, &doneAt, &closedAt, &answeredAt, &leftAt, &agentType)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, uiports.AnswerUIQuestionOutcome{NotRecipient: true}, nil
		}
		return 0, uiports.AnswerUIQuestionOutcome{}, fmt.Errorf("lock recipient status (%d, %d): %w", requestID, humanAgentID, err)
	}
	if !domain.IsHumanAgentType(agentType) || leftAt != nil {
		return 0, uiports.AnswerUIQuestionOutcome{NotRecipient: true}, nil
	}
	if doneAt != nil || closedAt != nil || answeredAt != nil {
		return 0, uiports.AnswerUIQuestionOutcome{AlreadyResolved: true}, nil
	}
	return statusID, uiports.AnswerUIQuestionOutcome{}, nil
}

func clearQuestionRemindersOnAnswerInTx(ctx context.Context, tx pgx.Tx, mode apiv3.QuestionAnswerMode, requestID, userID int64) error {
	if mode == apiv3.QuestionAnswerModeEach && userID > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1 AND user_id = $2`, requestID, userID); err != nil {
			return fmt.Errorf("clear reminder of %d for user %d: %w", requestID, userID, err)
		}
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, requestID); err != nil {
		return fmt.Errorf("clear reminders of %d: %w", requestID, err)
	}
	return nil
}

func settleQuestionOnAnswerInTx(ctx context.Context, tx pgx.Tx, mode apiv3.QuestionAnswerMode, params uiports.AnswerUIQuestionTxParams, enc contentCrypto) (bool, error) {
	settled := mode != apiv3.QuestionAnswerModeEach
	if mode == apiv3.QuestionAnswerModeEach {
		var stillWaiting bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM request_statuses rs
				JOIN agents a ON a.id = rs.agent_id
				WHERE rs.message_id = $1
				  AND a.agent_type IN ('human', 'guest')
				  AND rs.done_at IS NULL
				  AND rs.closed_at IS NULL
				  AND rs.left_at IS NULL
			)
		`, params.RequestID).Scan(&stillWaiting); err != nil {
			return false, fmt.Errorf("check remaining human recipients of %d: %w", params.RequestID, err)
		}
		settled = !stillWaiting
	}
	if !settled {
		return false, nil
	}
	if err := enc.markMessageAnswered(ctx, tx, params.RequestID, params.OptionsJSON, params.AnswerText, params.HumanAgentID, params.Now); err != nil {
		return false, err
	}
	return true, nil
}

func insertAnswerReplyInTx(ctx context.Context, tx pgx.Tx, params uiports.AnswerUIQuestionTxParams, event domain.MessageEvent, eventData []byte, enc contentCrypto) (int64, error) {
	sealedReply, err := enc.sealMessageFields(messageContentInput{
		threadID:    params.ThreadID,
		ownerUserID: params.ThreadOwnerUserID,
		teamID:      params.ThreadTeamID,
		kind:        domain.MessageKindMessage,
		content:     params.MessageContent,
		eventData:   eventData,
	})
	if err != nil {
		return 0, err
	}
	var replyMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, reply_to, created_at, event, event_data, content_key_id, search_marks)
		VALUES ($1, $2, $3, 'message', $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11)
		RETURNING id
	`, params.ThreadID, params.ThreadOwnerUserID, params.ThreadTeamID, params.HumanAgentID, sealedReply.content, params.RequestID, params.Now, string(event), sealedReply.eventData, sealedReply.contentKeyID, sealedReply.searchMarks).Scan(&replyMsgID); err != nil {
		return 0, fmt.Errorf("insert answer reply message: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, replyMsgID, params.Now, params.ThreadID); err != nil {
		return 0, fmt.Errorf("update thread %d last activity: %w", params.ThreadID, err)
	}
	return replyMsgID, nil
}

// CloseUIQuestionTx withdraws an "any" question or closes the person's row in an "each" one.
func (r *UIRepo) CloseUIQuestionTx(ctx context.Context, params uiports.CloseUIQuestionTxParams) (uiports.CloseUIQuestionOutcome, error) {
	var none uiports.CloseUIQuestionOutcome
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return none, fmt.Errorf("begin close ui question tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Message first, then the row: the order of the answer path.
	var modeStr string
	err = tx.QueryRow(ctx, `
		SELECT answer_mode FROM messages
		WHERE id = $1 AND kind = 'request' AND deleted_at IS NULL
		  AND answered_at IS NULL AND withdrawn_at IS NULL
		FOR UPDATE
	`, params.RequestID).Scan(&modeStr)
	if errors.Is(err, pgx.ErrNoRows) {
		return uiports.CloseUIQuestionOutcome{AlreadyResolved: true}, nil
	}
	if err != nil {
		return none, fmt.Errorf("lock question %d: %w", params.RequestID, err)
	}
	statusID, recCheck, err := lockHumanRecipientStatusInTx(ctx, tx, params.RequestID, params.HumanAgentID)
	if err != nil {
		return none, err
	}
	if recCheck.NotRecipient || recCheck.AlreadyResolved {
		return uiports.CloseUIQuestionOutcome{NotRecipient: recCheck.NotRecipient, AlreadyResolved: recCheck.AlreadyResolved}, nil
	}
	closeReason := params.Reason
	sealedStatus, err := r.crypto.sealRequestStatusFields(params.ThreadID, &closeReason, nil)
	if err != nil {
		return none, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE request_statuses
		SET done_at = $1, result = $2, content_key_id = $3
		WHERE id = $4 AND done_at IS NULL AND closed_at IS NULL AND left_at IS NULL
	`, params.Now, sealedStatus.result, sealedStatus.keyID, statusID); err != nil {
		return none, fmt.Errorf("resolve request status %d: %w", statusID, err)
	}

	outcome := uiports.CloseUIQuestionOutcome{Settled: true, Withdrawn: true}
	content := params.SystemContent
	if apiv3.QuestionAnswerMode(modeStr).Effective() == apiv3.QuestionAnswerModeEach {
		var note string
		outcome, note, err = closeOwnShareInTx(ctx, tx, params, r.crypto)
		content += " " + note
	} else {
		err = withdrawForEveryoneInTx(ctx, tx, params, r.crypto)
	}
	if err != nil {
		return none, err
	}
	if outcome.SystemMessageID, err = insertQuestionClosedLineInTx(ctx, tx, params, content, r.crypto); err != nil {
		return none, err
	}
	if err := tx.Commit(ctx); err != nil {
		return none, fmt.Errorf("commit close ui question tx: %w", err)
	}
	return outcome, nil
}

func withdrawForEveryoneInTx(ctx context.Context, tx pgx.Tx, params uiports.CloseUIQuestionTxParams, enc contentCrypto) error {
	if _, err := enc.markMessageWithdrawn(ctx, tx, params.RequestID, &params.HumanAgentID, params.Reason, params.Now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, params.RequestID); err != nil {
		return fmt.Errorf("clear reminders of %d: %w", params.RequestID, err)
	}
	return nil
}

func closeOwnShareInTx(ctx context.Context, tx pgx.Tx, params uiports.CloseUIQuestionTxParams, enc contentCrypto) (uiports.CloseUIQuestionOutcome, string, error) {
	var outcome uiports.CloseUIQuestionOutcome
	if _, err := tx.Exec(ctx, `
		DELETE FROM question_reminders
		WHERE message_id = $1 AND user_id = (SELECT user_id FROM agents WHERE id = $2)
	`, params.RequestID, params.HumanAgentID); err != nil {
		return outcome, "", fmt.Errorf("clear own reminder of %d: %w", params.RequestID, err)
	}
	states, err := loadQuestionAnswerStates(ctx, tx, []int64{params.RequestID}, true, enc)
	if err != nil {
		return outcome, "", err
	}
	state := states[params.RequestID]
	if state == nil {
		return outcome, "", fmt.Errorf("answer state of question %d is missing", params.RequestID)
	}
	outcome.Settled, outcome.AnswerState = state.Settled, state
	note := domain.FormatQuestionLeaveUnblockNote([]domain.QuestionUnblocked{buildQuestionUnblocked(params.RequestID, state)})
	if state.Settled {
		if outcome.Withdrawn, err = settleEachQuestionNobodyOwes(ctx, tx, params.RequestID, state, params.HumanAgentID, params.Reason, params.Now, enc); err != nil {
			return outcome, "", err
		}
	}
	return outcome, note, nil
}

func insertQuestionClosedLineInTx(ctx context.Context, tx pgx.Tx, params uiports.CloseUIQuestionTxParams, content string, enc contentCrypto) (int64, error) {
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventQuestionClosed), params.EventDataJSON)
	sealedSysContent, sealedSysEventData, sysKeyID, err := enc.sealSystemMessage(params.ThreadID, content, params.EventDataJSON, false)
	if err != nil {
		return 0, err
	}
	var sysMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, caused_by_agent, content, event, event_data, created_at, silent, content_key_id)
		VALUES ($1, $2, $3, 'system', $4, $5, 'question_closed', $6, $7, $8, $9)
		RETURNING id
	`, params.ThreadID, params.ThreadOwnerUserID, params.ThreadTeamID, params.HumanAgentID, sealedSysContent, sealedSysEventData, params.Now, silent, sysKeyID).Scan(&sysMsgID); err != nil {
		return 0, fmt.Errorf("insert question closed system message: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, sysMsgID, params.Now, params.ThreadID); err != nil {
		return 0, fmt.Errorf("update thread %d last activity: %w", params.ThreadID, err)
	}
	return sysMsgID, nil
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
	sealedContent, sealedEventData, contentKeyID, err := r.crypto.sealSystemMessage(p.ThreadID, p.SystemContent, p.EventDataJSON, false)
	if err != nil {
		return 0, err
	}
	var sysMsgID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, caused_by_agent, content, event, event_data, created_at, silent, content_key_id)
		VALUES ($1, $2, $3, 'system', $4, $5, 'question_reminder', $6, $7, $8, $9)
		RETURNING id
	`, p.ThreadID, p.ThreadOwnerUserID, p.ThreadTeamID, p.HumanAgentID, sealedContent, sealedEventData, p.Now, silent, contentKeyID).Scan(&sysMsgID); err != nil {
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
