package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var _ uiports.UIForYouHistoryRepository = (*UIRepo)(nil)

// forYouHistoryWhereSQL selects, among the requests m of a thread t, those ever
// addressed to the person $1 (through the agent ta) that they may still see. A
// human agent always has a user_id (check on agents), so the branch of For You
// for an unowned one is left out and ix_agents_user serves the person.
const forYouHistoryWhereSQL = `
	m.kind = 'request'
	AND m.deleted_at IS NULL
	AND ta.agent_type = 'human'
	AND ta.user_id = $1
	AND ` + uiUserSeesThreadSQL

const forYouHistoryKeysSelectSQL = `
	SELECT DISTINCT m.id, m.thread_id
	FROM agents ta
	JOIN request_statuses rs ON rs.agent_id = ta.id
	JOIN messages m ON m.id = rs.message_id
	JOIN threads t ON t.id = m.thread_id
	WHERE ` + forYouHistoryWhereSQL

const (
	forYouHistoryOlderKeysSQL = forYouHistoryKeysSelectSQL + ` AND m.id < $2 ORDER BY m.id DESC LIMIT $3`
	forYouHistoryNewerKeysSQL = forYouHistoryKeysSelectSQL + ` AND m.id > $2 ORDER BY m.id ASC LIMIT $3`
)

// forYouHistoryRowsSQL adds to the For You columns what became of the question.
var forYouHistoryRowsSQL = `
	SELECT DISTINCT ON (m.id) ` + forYouQuestionColumnsSQL + `,
	       ` + openRequestRowSQL("m", "rs") + ` AND m.withdrawn_at IS NULL AND t.state = 'open',
	       m.answer_mode,
	       m.answer_options, m.answer_text, m.answered_at,
	       COALESCE(NULLIF(hu.display_name, ''), hu.login, ''),
	       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.done_at, rs.left_at,
	       COALESCE(NULLIF(ru.display_name, ''), ru.login, ''),
	       m.withdrawn_at,
	       COALESCE(m.withdrawn_by, 0), ta.id, COALESCE(m.author_agent, 0), t.closed_at,
	       COALESCE(auto.status, ''), auto.option, auto.sent_at, auto.corrected_at,
	       correction.content, correction.content_key_id` + forYouQuestionJoinsSQL + `
	LEFT JOIN agents ha ON ha.id = m.answered_by
	LEFT JOIN machines hm ON hm.id = ha.machine_id
	LEFT JOIN users hu ON hu.id = COALESCE(ha.user_id, hm.owner_user_id)
	LEFT JOIN users ru ON ru.id = ta.user_id
	LEFT JOIN auto_answers auto ON auto.message_id = m.id
	LEFT JOIN LATERAL (
		SELECT c.content, c.content_key_id FROM messages c
		WHERE c.reply_to = m.id AND c.thread_id = m.thread_id
		  AND c.event = 'answer_corrected' AND c.deleted_at IS NULL
		ORDER BY c.id DESC
		LIMIT 1
	) correction ON TRUE
	WHERE m.id = ANY($2::bigint[]) AND ` + forYouHistoryWhereSQL + `
	ORDER BY m.id DESC, (rs.done_at IS NULL AND rs.closed_at IS NULL) DESC, ta.id ASC`

// ListForYouHistoryKeys implements uiports.UIForYouHistoryRepository.
func (r *UIRepo) ListForYouHistoryKeys(ctx context.Context, userID, from int64, newer bool, limit int) ([]uiports.UIForYouHistoryKey, error) {
	query := forYouHistoryOlderKeysSQL
	if newer {
		query = forYouHistoryNewerKeysSQL
	}
	rows, err := r.q(ctx).Query(ctx, query, userID, from, limit)
	if err != nil {
		return nil, fmt.Errorf("query question history: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[uiports.UIForYouHistoryKey])
	if err != nil {
		return nil, fmt.Errorf("read question history: %w", err)
	}
	return keys, nil
}

// ListForYouHistoryRows implements uiports.UIForYouHistoryRepository.
func (r *UIRepo) ListForYouHistoryRows(ctx context.Context, userID int64, requestIDs []int64, now time.Time) ([]uiports.UIForYouHistoryRow, error) {
	rows, err := r.q(ctx).Query(ctx, forYouHistoryRowsSQL, userID, requestIDs)
	if err != nil {
		return nil, fmt.Errorf("query question history rows: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIForYouHistoryRow, 0, len(requestIDs))
	questions := make([]uiports.UIPendingRequest, 0, len(requestIDs))
	var foreignReqs []forYouPendingReqMeta
	var foreignAgentIDs []int64
	for rows.Next() {
		var (
			row                         uiports.UIForYouHistoryRow
			answerMode                  string
			options, rowOptions         []byte
			answerText, rowAnswerText   *string
			rowStatusKeyID              *string
			rowAnsweredAt               *time.Time
			rowDoneAt, rowLeftAt        *time.Time
			rowAnsweredByName           string
			corrContent, corrKeyID      *string
			withdrawnBy, reader, author int64
		)
		question, msgKeyID, foreign, err := r.scanForYouQuestion(rows, userID,
			&row.Waiting, &answerMode,
			&options, &answerText, &row.AnsweredAt, &row.AnsweredByName,
			&rowOptions, &rowAnswerText, &rowStatusKeyID, &rowAnsweredAt, &rowDoneAt, &rowLeftAt, &rowAnsweredByName,
			&row.WithdrawnAt,
			&withdrawnBy, &reader, &author, &row.ThreadClosedAt,
			&row.AutoStatus, &row.AutoOption, &row.AutoSentAt, &row.AutoCorrectedAt, &corrContent, &corrKeyID)
		if err != nil {
			return nil, err
		}
		effMode := apiv3.QuestionAnswerMode(answerMode).Effective()
		question.AnswerMode = effMode
		row.WithdrawnBy = string(domain.QuestionCloserOf(withdrawnBy, reader, author))
		if question.ExpiredAt != nil {
			row.WithdrawnBy = string(apiv3.QuestionCloserExpired)
		}
		if effMode == apiv3.QuestionAnswerModeEach {
			rowAnswerText, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", question.ThreadID), rowStatusKeyID, rowAnswerText)
			if err != nil {
				return nil, fmt.Errorf("open request %d recipient answer_text: %w", question.MessageID, err)
			}
			options = rowOptions
			row.AnswerText = derefText(rowAnswerText)
			row.AnsweredAt = rowAnsweredAt
			if rowAnsweredAt != nil {
				row.AnsweredByName = rowAnsweredByName
			} else {
				row.AnsweredByName = ""
			}
			if rowAnsweredAt == nil && rowDoneAt != nil && rowLeftAt == nil {
				row.WithdrawnAt = rowDoneAt
				row.WithdrawnBy = string(apiv3.QuestionCloserReader)
			}
		} else if row.AnswerText, err = r.crypto.openMessageOptString(question.ThreadID, "answer_text", msgKeyID, answerText); err != nil {
			return nil, err
		}
		if row.AnswerOptions, err = decodeCardInts(options); err != nil {
			return nil, fmt.Errorf("decode answer options of request %d: %w", question.MessageID, err)
		}
		if row.CorrectionMessage, err = r.crypto.openMessageOptString(question.ThreadID, "content", corrKeyID, corrContent); err != nil {
			return nil, err
		}
		if foreign != nil {
			foreign.idx = len(questions)
			foreignReqs = append(foreignReqs, *foreign)
			foreignAgentIDs = append(foreignAgentIDs, foreign.agentID)
		}
		questions = append(questions, question)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate question history rows: %w", err)
	}
	rows.Close()
	r.applyForYouPublicRequestNames(ctx, questions, foreignReqs, foreignAgentIDs, userID, now)
	if err := r.attachQuestionAnswerStates(ctx, questions); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].UIPendingRequest = questions[i]
	}
	return out, nil
}

const forYouQuestionColumnsSQL = `
		       m.id, m.thread_id, t.subject, t.content_key_id, t.team_id,
		       COALESCE(aa.id, 0), COALESCE(aa.agent_type, ''),
		       COALESCE(aa.user_id, am.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, ''),
		       (gw.id IS NOT NULL) AS is_guest,
		       CASE WHEN aa.id IS NULL THEN '' WHEN gw.id IS NOT NULL THEN gw.name ELSE aa.name END,
		       COALESCE(am.name, ''),
		       COALESCE(am.owner_user_id IS NOT NULL AND am.owner_user_id <> $1, FALSE),
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN s.code
		         ELSE NULL
		       END,
		       s.role,
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN NULLIF(aa.repo, '')
		         ELSE NULL
		       END,
		       m.content,
		       m.summary, m.options, m.content_key_id, m.recommended, m.created_at,
		       rs.received_at, rs.started_at, rs.eta_minutes, qr.remind_at, m.confidences, m.stakes,
		       ps.display_name, rc.slot, rc.color, m.urgency, m.expires_at, m.expired_at`

func (r *UIRepo) scanForYouQuestion(row pgx.Rows, userID int64, extra ...any) (uiports.UIPendingRequest, *string, *forYouPendingReqMeta, error) {
	var (
		item          uiports.UIPendingRequest
		threadKeyID   *string
		summary       *string
		contentKeyID  *string
		teamID        *int64
		authorID      int64
		authorType    string
		authorOwner   int64
		ownerName     string
		isGuest       bool
		authorName    string
		machine       string
		machineHidden bool
		confidences   []byte
		stakes        *string
		projectName   *string
		colorHex      *string
	)
	dest := []any{
		&item.MessageID, &item.ThreadID, &item.ThreadSubject, &threadKeyID, &teamID,
		&authorID, &authorType, &authorOwner, &ownerName, &isGuest,
		&authorName, &machine, &machineHidden, &item.AuthorSessionCode, &item.AuthorSessionRole, &item.AuthorRepo,
		&item.Content, &summary, &item.Options, &contentKeyID,
		&item.Recommended, &item.CreatedAt,
		&item.ReceivedAt, &item.StartedAt, &item.ETAMinutes, &item.RemindAt,
		&confidences, &stakes, &projectName, &item.ColorSlot, &colorHex, &item.Urgency, &item.ExpiresAt, &item.ExpiredAt,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return item, nil, nil, fmt.Errorf("scan pending request: %w", err)
	}
	var err error
	if item.Content, err = r.crypto.openMessageText(item.ThreadID, "content", contentKeyID, item.Content); err != nil {
		return item, nil, nil, err
	}
	if item.Summary, err = r.crypto.openMessageOptString(item.ThreadID, "summary", contentKeyID, summary); err != nil {
		return item, nil, nil, err
	}
	if item.Options, err = r.crypto.openMessageJSON(item.ThreadID, "options", contentKeyID, item.Options); err != nil {
		return item, nil, nil, err
	}
	if item.ThreadSubject, err = r.crypto.readThreadText(item.ThreadID, "subject", threadKeyID, item.ThreadSubject); err != nil {
		return item, nil, nil, fmt.Errorf("open thread %d subject: %w", item.ThreadID, err)
	}
	item.AuthorHandle = forYouAuthorHandle(authorID, isGuest, authorName, authorType, machine, machineHidden)
	confs, err := decodeCardInts(confidences)
	if err != nil {
		return item, nil, nil, fmt.Errorf("decode confidences of request %d: %w", item.MessageID, err)
	}
	item.Confidences = confs
	item.Stakes = derefText(stakes)
	item.ProjectName = derefText(projectName)
	item.ColorHex = derefText(colorHex)
	trimmedContent := strings.Trim(item.Content, " ")
	if trimmedContent == "" {
		trimmedContent = strings.Trim(item.Summary, " ")
	}
	item.Content = trimmedContent
	item.AuthorAgentType = authorType
	if authorID > 0 && authorOwner > 0 && authorOwner != userID && !isGuest && !domain.IsHumanAgentType(authorType) && !domain.IsGuestAgentType(authorType) {
		return item, contentKeyID, &forYouPendingReqMeta{agentID: authorID, teamID: teamID, agentType: authorType, ownerName: ownerName}, nil
	}
	return item, contentKeyID, nil, nil
}
