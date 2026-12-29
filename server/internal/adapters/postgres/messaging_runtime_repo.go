package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (r *MessagingRepo) RemoveParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		tag interface{ RowsAffected() int64 }
		err error
	)
	if sessionID != nil && *sessionID > 0 {
		tag, err = q.Exec(ctx, `
			DELETE FROM thread_participants
			WHERE thread_id = $1 AND agent_id = $2 AND session_id = $3
		`, threadID, agentID, *sessionID)
		if err == nil && tag.RowsAffected() == 0 {
			// Fall back to removing the agent-level participation row if the session joined via it.
			tag, err = q.Exec(ctx, `
				DELETE FROM thread_participants
				WHERE thread_id = $1 AND agent_id = $2 AND session_id IS NULL
			`, threadID, agentID)
		}
	} else {
		tag, err = q.Exec(ctx, `
			DELETE FROM thread_participants
			WHERE thread_id = $1 AND agent_id = $2
		`, threadID, agentID)
	}
	if err != nil {
		return 0, fmt.Errorf("remove participant agent=%d from thread %d: %w", agentID, threadID, err)
	}
	return tag.RowsAffected(), nil
}

func (r *MessagingRepo) CountThreadParticipants(ctx context.Context, threadID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var count int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1`, threadID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count participants for thread %d: %w", threadID, err)
	}
	return count, nil
}

func (r *MessagingRepo) WithdrawRequest(ctx context.Context, messageID, withdrawnByAgentID int64, reason string, now time.Time) (domain.Message, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE messages
		SET withdrawn_at = $2,
		    withdrawn_by = $3,
		    withdrawn_reason = $4
		WHERE id = $1
		  AND kind = 'request'
		  AND withdrawn_at IS NULL
		  AND deleted_at IS NULL
	`, messageID, now, withdrawnByAgentID, reason)
	if err != nil {
		return domain.Message{}, fmt.Errorf("withdraw request %d: %w", messageID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Message{}, domain.ErrConflict
	}
	if _, err := q.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, messageID); err != nil {
		return domain.Message{}, fmt.Errorf("clear reminders of withdrawn request %d: %w", messageID, err)
	}
	return r.GetMessage(ctx, messageID)
}

func (r *MessagingRepo) UnblockQuestionsOnParticipantLeave(
	ctx context.Context,
	threadID, agentID int64,
	userID *int64,
	now time.Time,
) ([]domain.QuestionUnblocked, error) {
	return unblockQuestionsOnLeave(ctx, QuerierFromContext(ctx, r.pool), threadID, agentID, userID, now)
}

type leavingOpenQuestion struct {
	messageID int64
	mode      apiv3.QuestionAnswerMode
	statusID  int64
	userID    *int64
}

func lockOpenQuestionsForLeavingAgent(
	ctx context.Context,
	querier Querier,
	threadID, agentID int64,
) ([]leavingOpenQuestion, error) {
	rows, err := querier.Query(ctx, `
		SELECT m.id, m.answer_mode, rs.id, a.user_id
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents a ON a.id = rs.agent_id
		WHERE m.thread_id = $1
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND m.answered_at IS NULL
		  AND rs.agent_id = $2
		  AND rs.done_at IS NULL
		  AND rs.left_at IS NULL
		  AND a.agent_type IN ('human', 'guest')
		ORDER BY m.id ASC
		FOR UPDATE OF m, rs
	`, threadID, agentID)
	if err != nil {
		return nil, fmt.Errorf("find open questions for leaving participant %d in thread %d: %w", agentID, threadID, err)
	}
	var targets []leavingOpenQuestion
	for rows.Next() {
		var (
			item    leavingOpenQuestion
			modeStr string
		)
		if scanErr := rows.Scan(&item.messageID, &modeStr, &item.statusID, &item.userID); scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("scan leaving participant question: %w", scanErr)
		}
		item.mode = apiv3.QuestionAnswerMode(modeStr).Effective()
		targets = append(targets, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate leaving participant questions: %w", err)
	}
	return targets, nil
}

func clearLeavingQuestionReminder(ctx context.Context, querier Querier, messageID int64, userID, fallbackUserID *int64) error {
	reminderUserID := userID
	if reminderUserID == nil || *reminderUserID <= 0 {
		reminderUserID = fallbackUserID
	}
	if reminderUserID == nil || *reminderUserID <= 0 {
		return nil
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM question_reminders WHERE message_id = $1 AND user_id = $2
	`, messageID, *reminderUserID); err != nil {
		return fmt.Errorf("clear reminder on question %d for leaving user: %w", messageID, err)
	}
	return nil
}

func unblockQuestionsOnLeave(
	ctx context.Context,
	querier Querier,
	threadID, agentID int64,
	userID *int64,
	now time.Time,
) ([]domain.QuestionUnblocked, error) {
	targets, err := lockOpenQuestionsForLeavingAgent(ctx, querier, threadID, agentID)
	if err != nil || len(targets) == 0 {
		return nil, err
	}

	msgIDs := make([]int64, 0, len(targets))
	for _, target := range targets {
		if _, err := querier.Exec(ctx, `
			UPDATE request_statuses
			SET left_at = $1, done_at = $1, result = 'Left the thread'
			WHERE id = $2 AND done_at IS NULL AND left_at IS NULL
		`, now, target.statusID); err != nil {
			return nil, fmt.Errorf("mark left on request status %d: %w", target.statusID, err)
		}
		if err := clearLeavingQuestionReminder(ctx, querier, target.messageID, userID, target.userID); err != nil {
			return nil, err
		}
		msgIDs = append(msgIDs, target.messageID)
	}

	states, err := loadQuestionAnswerStates(ctx, querier, msgIDs, false)
	if err != nil {
		return nil, err
	}

	unblocked := make([]domain.QuestionUnblocked, 0, len(targets))
	for _, target := range targets {
		state := states[target.messageID]
		if state == nil {
			continue
		}
		if target.mode == apiv3.QuestionAnswerModeEach && state.Settled {
			if _, err := settleEachQuestionNobodyOwes(ctx, querier, target.messageID, state, agentID, "Left the thread", now); err != nil {
				return nil, err
			}
		}
		if target.mode == apiv3.QuestionAnswerModeEach || state.Settled {
			unblocked = append(unblocked, buildQuestionUnblocked(target.messageID, state))
		}
	}
	return unblocked, nil
}

func settleUnblockedEachQuestion(ctx context.Context, querier Querier, messageID int64, last apiv3.QuestionRecipientAnswer, now time.Time) error {
	var optsJSON []byte
	if len(last.Options) > 0 {
		optsJSON, _ = json.Marshal(last.Options)
	}
	var textPtr *string
	if last.Text != "" {
		textVal := last.Text
		textPtr = &textVal
	}
	if _, err := querier.Exec(ctx, `
		UPDATE messages
		SET answer_options = $1, answer_text = $2, answered_at = $3, answered_by = $4
		WHERE id = $5 AND answered_at IS NULL AND withdrawn_at IS NULL
	`, optsJSON, textPtr, now, last.AgentID, messageID); err != nil {
		return fmt.Errorf("settle unblocked each question %d: %w", messageID, err)
	}
	return nil
}

// settleEachQuestionNobodyOwes ends an each-person question that waits for no
// one: with the answers received, or withdrawn (true) when there are none.
func settleEachQuestionNobodyOwes(ctx context.Context, querier Querier, messageID int64, state *apiv3.QuestionAnswerState, byAgentID int64, reason string, now time.Time) (bool, error) {
	if len(state.Answers) > 0 {
		return false, settleUnblockedEachQuestion(ctx, querier, messageID, state.Answers[len(state.Answers)-1], now)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE messages
		SET withdrawn_at = $1, withdrawn_by = $2, withdrawn_reason = $3
		WHERE id = $4 AND answered_at IS NULL AND withdrawn_at IS NULL
	`, now, byAgentID, reason, messageID); err != nil {
		return false, fmt.Errorf("withdraw each question %d: %w", messageID, err)
	}
	if _, err := querier.Exec(ctx, `DELETE FROM question_reminders WHERE message_id = $1`, messageID); err != nil {
		return false, fmt.Errorf("clear reminders of %d: %w", messageID, err)
	}
	return true, nil
}

func buildQuestionUnblocked(messageID int64, state *apiv3.QuestionAnswerState) domain.QuestionUnblocked {
	missing := make([]string, 0, len(state.Missing))
	for _, person := range state.Missing {
		if person.Handle != "" {
			missing = append(missing, person.Handle)
		} else if person.Name != "" {
			missing = append(missing, person.Name)
		}
	}
	return domain.QuestionUnblocked{
		RequestID:      messageID,
		Mode:           state.Mode,
		Settled:        state.Settled,
		AnsweredCount:  state.AnsweredCount,
		ExpectedCount:  state.ExpectedCount,
		MissingHandles: missing,
	}
}

func (r *MessagingRepo) CreateAnnouncement(ctx context.Context, messageID, teamID int64, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO announcements (message_id, team_id, created_at)
		VALUES ($1, $2, $3)
	`, messageID, teamID, now); err != nil {
		return fmt.Errorf("create announcement %d: %w", messageID, err)
	}
	return nil
}

func (r *MessagingRepo) GetAnnouncementTeamID(ctx context.Context, messageID int64) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var teamID int64
	err := q.QueryRow(ctx, `SELECT team_id FROM announcements WHERE message_id = $1`, messageID).Scan(&teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, fmt.Errorf("lookup announcement team %d: %w", messageID, err)
	}
	return teamID, nil
}

func (r *MessagingRepo) TakeAnnouncement(ctx context.Context, messageID, agentID int64, sessionID *int64, now time.Time) (domain.AnnouncementTake, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		threadID int64
		teamID   int64
		teamName string
	)
	err := q.QueryRow(ctx, `
		SELECT m.thread_id, a.team_id, t.name
		FROM announcements a
		JOIN messages m ON m.id = a.message_id
		JOIN teams t ON t.id = a.team_id
		WHERE a.message_id = $1
	`, messageID).Scan(&threadID, &teamID, &teamName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AnnouncementTake{}, domain.ErrNotFound
		}
		return domain.AnnouncementTake{}, fmt.Errorf("lookup announcement %d: %w", messageID, err)
	}

	var out domain.AnnouncementTake
	out.MessageID = messageID
	out.ThreadID = threadID
	out.TeamID = teamID
	out.TeamName = teamName
	err = q.QueryRow(ctx, `
		INSERT INTO announcement_takes (message_id, agent_id, session_id, taken_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, agent_id, session_id, taken_at
	`, messageID, agentID, sessionID, now).Scan(&out.ID, &out.AgentID, &out.SessionID, &out.TakenAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.AnnouncementTake{}, domain.ErrConflict
		}
		return domain.AnnouncementTake{}, fmt.Errorf("take announcement %d: %w", messageID, err)
	}
	handle, _ := r.GetAgentHandle(ctx, agentID)
	out.AgentHandle = handle
	return out, nil
}

// SetAnnouncementTakeLiaisonThread stores the 1-1 thread opened for a take.
func (r *MessagingRepo) SetAnnouncementTakeLiaisonThread(ctx context.Context, takeID, threadID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `UPDATE announcement_takes SET liaison_thread_id = $2 WHERE id = $1`, takeID, threadID); err != nil {
		return fmt.Errorf("set take %d liaison thread: %w", takeID, err)
	}
	return nil
}

func (r *MessagingRepo) ReleaseAnnouncement(ctx context.Context, messageID, agentID int64, now time.Time) (domain.AnnouncementTake, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out      domain.AnnouncementTake
		threadID int64
		teamID   int64
		teamName string
	)
	err := q.QueryRow(ctx, `
		SELECT m.thread_id, a.team_id, t.name
		FROM announcements a
		JOIN messages m ON m.id = a.message_id
		JOIN teams t ON t.id = a.team_id
		WHERE a.message_id = $1
	`, messageID).Scan(&threadID, &teamID, &teamName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AnnouncementTake{}, domain.ErrNotFound
		}
		return domain.AnnouncementTake{}, fmt.Errorf("lookup announcement %d: %w", messageID, err)
	}

	err = q.QueryRow(ctx, `
		UPDATE announcement_takes
		SET released_at = $3,
		    released_reason = 'released'
		WHERE message_id = $1
		  AND agent_id = $2
		  AND released_at IS NULL
		RETURNING id, agent_id, session_id, taken_at, released_at
	`, messageID, agentID, now).Scan(&out.ID, &out.AgentID, &out.SessionID, &out.TakenAt, &out.ReleasedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AnnouncementTake{}, domain.ErrConflict
		}
		return domain.AnnouncementTake{}, fmt.Errorf("release announcement %d: %w", messageID, err)
	}
	out.MessageID = messageID
	out.ThreadID = threadID
	out.TeamID = teamID
	out.TeamName = teamName
	handle, _ := r.GetAgentHandle(ctx, agentID)
	out.AgentHandle = handle
	return out, nil
}
