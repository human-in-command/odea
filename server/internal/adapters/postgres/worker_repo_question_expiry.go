package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var _ workerports.QuestionExpiryRepository = (*WorkerRepo)(nil)

const questionExpiredReason = "expired"

var questionExpiryDueWhereSQL = `
		m.kind = 'request'
		  AND m.expires_at IS NOT NULL
		  AND m.expires_at <= $1
		  AND m.withdrawn_at IS NULL
		  AND m.answered_at IS NULL
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND EXISTS (
		      SELECT 1 FROM request_statuses rs
		      WHERE rs.message_id = m.id AND ` + openRequestRowSQL("m", "rs") + `
		  )`

var questionExpiryDueSQL = `
	SELECT m.id
	FROM messages m
	WHERE ` + questionExpiryDueWhereSQL + `
	ORDER BY m.expires_at, m.id
	LIMIT $2`

func (r *WorkerRepo) ListDueQuestionExpiries(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, questionExpiryDueSQL, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list due question expiries: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var messageID int64
		if err := rows.Scan(&messageID); err != nil {
			return nil, fmt.Errorf("scan due question expiry: %w", err)
		}
		out = append(out, messageID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due question expiries: %w", err)
	}
	return out, nil
}

type dueQuestion struct {
	threadID      int64
	authorAgent   int64
	authorSession *int64
	threadState   string
}

func (r *WorkerRepo) ExpireQuestion(ctx context.Context, messageID int64, now time.Time) (domain.QuestionExpiry, bool, error) {
	var none domain.QuestionExpiry
	querier := QuerierFromContext(ctx, r.pool)
	question, due, err := lockDueQuestion(ctx, querier, messageID, now)
	if err != nil || !due {
		return none, false, err
	}
	states, err := loadQuestionAnswerStates(ctx, querier, []int64{messageID}, false, r.crypto)
	if err != nil {
		return none, false, fmt.Errorf("read answers of question %d: %w", messageID, err)
	}
	answers := 0
	if state := states[messageID]; state != nil && state.Mode == apiv3.QuestionAnswerModeEach && len(state.Answers) > 0 {
		answers = len(state.Answers)
		err = settleExpiredEachQuestion(ctx, querier, messageID, state, now, r.crypto)
	} else {
		var withdrawn bool
		withdrawn, err = r.closeUnansweredQuestion(ctx, querier, question.threadID, messageID, now)
		if err == nil && !withdrawn {
			return none, false, nil
		}
	}
	if err != nil {
		return none, false, err
	}
	if _, err := querier.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, messageID); err != nil {
		return none, false, fmt.Errorf("clear reminders of expired question %d: %w", messageID, err)
	}
	outcome := domain.QuestionExpiry{ThreadID: question.threadID, RequestID: messageID, AuthorSessionID: question.authorSession}
	if question.threadState != domain.ThreadStateOpen {
		return outcome, true, nil
	}
	expiredEvent := domain.QuestionExpiredEvent{RequestID: messageID, Answers: answers}
	if question.authorAgent > 0 {
		recipient := domain.FeedbackRecipient{AgentID: question.authorAgent}
		if question.authorSession != nil {
			recipient.SessionID = *question.authorSession
		}
		expiredEvent.Recipients = []domain.FeedbackRecipient{recipient}
	}
	event, data, err := domain.EncodeEventFields(expiredEvent)
	if err != nil {
		return none, false, err
	}
	lineID, _, err := insertSystemMessage(ctx, querier, question.threadID, domain.QuestionExpiredText(messageID, answers), event, data, nil, nil, now, r.crypto)
	if err != nil {
		return none, false, fmt.Errorf("write expiry line of question %d: %w", messageID, err)
	}
	outcome.LineMessageID = lineID
	return outcome, true, nil
}

func (r *WorkerRepo) closeUnansweredQuestion(ctx context.Context, querier Querier, threadID, messageID int64, now time.Time) (bool, error) {
	withdrawn, err := r.crypto.markMessageWithdrawn(ctx, querier, messageID, nil, questionExpiredReason, now)
	if err != nil || !withdrawn {
		return false, err
	}
	if _, err := querier.Exec(ctx, `UPDATE messages SET expired_at = $2 WHERE id = $1`, messageID, now); err != nil {
		return false, fmt.Errorf("mark question %d expired: %w", messageID, err)
	}
	result := questionExpiredReason
	sealed, err := r.crypto.sealRequestStatusFields(threadID, &result, nil)
	if err != nil {
		return false, err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE request_statuses
		SET done_at = $2, result = $3, content_key_id = $4
		WHERE message_id = $1 AND done_at IS NULL AND closed_at IS NULL
	`, messageID, now, sealed.result, sealed.keyID); err != nil {
		return false, fmt.Errorf("end the recipients of question %d: %w", messageID, err)
	}
	return true, nil
}

func lockDueQuestion(ctx context.Context, querier Querier, messageID int64, now time.Time) (dueQuestion, bool, error) {
	var question dueQuestion
	if err := querier.QueryRow(ctx, `SELECT m.thread_id, COALESCE(m.author_agent, 0), m.author_session, t.state
		FROM messages m JOIN threads t ON t.id = m.thread_id WHERE m.id = $1 FOR UPDATE OF m`, messageID).
		Scan(&question.threadID, &question.authorAgent, &question.authorSession, &question.threadState); err != nil {
		return question, false, fmt.Errorf("lock question %d: %w", messageID, err)
	}
	if _, err := querier.Exec(ctx, `SELECT 1 FROM request_statuses WHERE message_id = $1 ORDER BY id FOR UPDATE`, messageID); err != nil {
		return question, false, fmt.Errorf("lock recipients of question %d: %w", messageID, err)
	}
	var due bool
	if err := querier.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM messages m WHERE `+questionExpiryDueWhereSQL+` AND m.id = $2)`, now, messageID).Scan(&due); err != nil {
		return question, false, fmt.Errorf("recheck expiry of question %d: %w", messageID, err)
	}
	return question, due, nil
}

func settleExpiredEachQuestion(ctx context.Context, querier Querier, messageID int64, state *apiv3.QuestionAnswerState, now time.Time, enc contentCrypto) error {
	if err := settleUnblockedEachQuestion(ctx, querier, messageID, state.Answers[len(state.Answers)-1], now, enc); err != nil {
		return fmt.Errorf("settle question %d with its answers: %w", messageID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE request_statuses
		SET closed_at = $2, closed_cause = $3
		WHERE message_id = $1 AND done_at IS NULL AND closed_at IS NULL
	`, messageID, now, string(domain.RequestClosedCauseExpired)); err != nil {
		return fmt.Errorf("close the open recipients of question %d: %w", messageID, err)
	}
	return nil
}
