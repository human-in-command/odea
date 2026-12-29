package postgres

// MessagingRepo requests: thread and personal request listings, request
// statuses and open human questions.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"strings"
	"time"
)

func (r *MessagingRepo) ListThreadRequests(ctx context.Context, threadID, readsFrom int64, state string, limit int, afterID, beforeID int64) ([]domain.Message, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	if limit > apiv3.PageLimitMax+1 {
		limit = apiv3.PageLimitMax + 1
	}
	onlyOpen := state == "" || state == "open"

	baseWhere := `
		WHERE msg.thread_id = $1
		  AND msg.id >= $2
		  AND msg.kind = 'request'
		  AND msg.deleted_at IS NULL
		  AND msg.withdrawn_at IS NULL
		  AND (NOT $3::boolean OR EXISTS (
			SELECT 1 FROM request_statuses rs
			WHERE rs.message_id = msg.id AND ` + openRequestRowSQL("msg", "rs") + `
		  ))
	`
	var total int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM messages msg `+baseWhere, threadID, readsFrom, onlyOpen).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count requests in thread %d: %w", threadID, err)
	}

	orderClause := `ORDER BY msg.id ASC`
	if beforeID > 0 {
		orderClause = `ORDER BY msg.id DESC`
	}

	rows, err := q.Query(ctx, messageSelect+baseWhere+`
		  AND ($4::bigint = 0 OR msg.id > $4)
		  AND ($5::bigint = 0 OR msg.id < $5)
		`+orderClause+`
		LIMIT $6
	`, threadID, readsFrom, onlyOpen, afterID, beforeID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list requests in thread %d: %w", threadID, err)
	}
	defer rows.Close()

	out := make([]domain.Message, 0)
	for rows.Next() {
		item, err := scanMessage(rows, r.crypto)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate requests: %w", err)
	}
	if beforeID > 0 && len(out) > 1 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, total, nil
}

// countMyRequests runs the count side of the my-requests query.
func countMyRequests(ctx context.Context, q Querier, filter domain.MyRequestFilter, onlyOpen bool, teamIDs []int64, baseWhere string) (int, error) {
	var total int
	if err := q.QueryRow(ctx,
		`SELECT COUNT(*) FROM messages msg JOIN threads t ON t.id = msg.thread_id `+baseWhere,
		filter.AgentID, filter.SessionID, onlyOpen, filter.OwnerUserID, teamIDs,
	).Scan(&total); err != nil {
		return 0, fmt.Errorf("count my requests for agent %d: %w", filter.AgentID, err)
	}
	return total, nil
}

// scanMyRequestRows scans the my-requests rows with their thread labels.
func (r *MessagingRepo) scanMyRequestRows(rows pgx.Rows) ([]domain.MyRequestItem, error) {
	out := make([]domain.MyRequestItem, 0)
	for rows.Next() {
		var (
			msg             domain.Message
			summary         *string
			deletedReason   *string
			withdrawnReason *string
			contentKeyID    *string
			threadSubject   string
			threadKeyID     *string
			threadType      string
		)
		if err := rows.Scan(
			&msg.ID, &msg.ThreadID, &msg.OwnerUserID, &msg.TeamID, &msg.Kind,
			&msg.AuthorAgent, &msg.AuthorSession,
			&msg.AuthorName, &msg.AuthorMachine, &msg.AuthorCode,
			&msg.CausedByAgent, &msg.CausedBySession,
			&msg.Content, &summary,
			&msg.ReplyTo, &msg.ReplyToDefaulted,
			&msg.Event, &msg.EventData, &msg.Display,
			&msg.CreatedAt, &msg.DeletedAt, &msg.DeletedBy, &deletedReason,
			&msg.ArchivedAt, &msg.WithdrawnAt, &withdrawnReason,
			&contentKeyID,
			&threadSubject, &threadKeyID, &threadType,
		); err != nil {
			return nil, fmt.Errorf("scan my request: %w", err)
		}
		var err error
		if msg.Content, err = r.crypto.openMessageText(msg.ThreadID, "content", contentKeyID, msg.Content); err != nil {
			return nil, err
		}
		if msg.Summary, err = r.crypto.openMessageOptString(msg.ThreadID, "summary", contentKeyID, summary); err != nil {
			return nil, err
		}
		if msg.EventData, err = r.crypto.openMessageEventData(msg.ThreadID, contentKeyID, msg.EventData); err != nil {
			return nil, err
		}
		if msg.DeletedReason, err = r.crypto.openMessageOptString(msg.ThreadID, "deleted_reason", contentKeyID, deletedReason); err != nil {
			return nil, err
		}
		if msg.WithdrawnReason, err = r.crypto.openMessageOptString(msg.ThreadID, "withdrawn_reason", contentKeyID, withdrawnReason); err != nil {
			return nil, err
		}
		if threadSubject, err = r.crypto.readThreadText(msg.ThreadID, "subject", threadKeyID, threadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", msg.ThreadID, err)
		}
		out = append(out, domain.MyRequestItem{
			Message:       msg,
			ThreadSubject: threadSubject,
			ThreadType:    threadType,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate my requests: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) ListMyRequests(ctx context.Context, filter domain.MyRequestFilter) ([]domain.MyRequestItem, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	limit := filter.Limit
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	if limit > apiv3.PageLimitMax+1 {
		limit = apiv3.PageLimitMax + 1
	}
	teamIDs := filter.TeamIDs
	if teamIDs == nil {
		teamIDs = []int64{}
	}
	onlyOpen := filter.State == "" || filter.State == "open"

	const baseFrom = `
		FROM messages msg
		JOIN threads t ON t.id = msg.thread_id
		LEFT JOIN agents a ON a.id = msg.author_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = msg.author_session
	`
	baseWhere := `
		WHERE msg.kind = 'request'
		  AND EXISTS (
			SELECT 1 FROM request_statuses rs
			WHERE rs.message_id = msg.id
			  AND rs.agent_id = $1
			  AND (rs.session_id IS NULL OR ($2::bigint IS NOT NULL AND rs.session_id = $2))
			  AND (NOT $3::boolean OR ` + openRequestRowSQL("msg", "rs") + `)
		  )
		  AND (
			NOT $3::boolean OR (
				msg.deleted_at IS NULL
				AND msg.withdrawn_at IS NULL
				AND t.state = 'open'
			)
		  )
		  AND (
			(t.scope = 'personal' AND t.owner_user_id = $4)
			OR (t.scope = 'team' AND t.team_id IS NOT NULL AND (
				(COALESCE(t.team_visibility, 'team') = 'team' AND t.team_id = ANY($5::bigint[]))
				OR EXISTS (
					SELECT 1 FROM thread_participants tp
					WHERE tp.thread_id = t.id
					  AND tp.agent_id = $1
					  AND (tp.session_id IS NULL OR ($2::bigint IS NOT NULL AND tp.session_id = $2))
				)
			))
		  )
	`

	total, err := countMyRequests(ctx, q, filter, onlyOpen, teamIDs, baseWhere)
	if err != nil {
		return nil, 0, err
	}

	orderClause := `ORDER BY msg.id ASC`
	if filter.BeforeID > 0 {
		orderClause = `ORDER BY msg.id DESC`
	}

	const selectCols = `
		SELECT msg.id, msg.thread_id, msg.owner_user_id, msg.team_id, msg.kind,
		       msg.author_agent, msg.author_session,
		       COALESCE(a.name, ''),
		       COALESCE(CASE WHEN a.agent_type = 'human' THEN 'odea' ELSE m.name END, ''),
		       COALESCE(s.code, ''),
		       msg.caused_by_agent, msg.caused_by_session,
		       msg.content, msg.summary,
		       msg.reply_to, msg.reply_to_defaulted,
		       COALESCE(msg.event, ''), msg.event_data, COALESCE(msg.display, ''),
		       msg.created_at, msg.deleted_at, COALESCE(msg.deleted_by, ''), msg.deleted_reason,
		       msg.archived_at, msg.withdrawn_at, msg.withdrawn_reason,
		       msg.content_key_id,
		       t.subject, t.content_key_id, t.type
	`

	rows, err := q.Query(ctx, selectCols+baseFrom+baseWhere+`
		  AND ($6::bigint = 0 OR msg.id > $6)
		  AND ($7::bigint = 0 OR msg.id < $7)
		`+orderClause+`
		LIMIT $8
	`, filter.AgentID, filter.SessionID, onlyOpen, filter.OwnerUserID, teamIDs,
		filter.AfterID, filter.BeforeID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list my requests for agent %d: %w", filter.AgentID, err)
	}
	defer rows.Close()

	out, err := r.scanMyRequestRows(rows)
	if err != nil {
		return nil, 0, err
	}
	if filter.BeforeID > 0 && len(out) > 1 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, total, nil
}

func (r *MessagingRepo) CreateRequestStatus(ctx context.Context, rs domain.RequestStatus) (domain.RequestStatus, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		out      domain.RequestStatus
		result   *string
		keyID    *string
		threadID int64
	)
	err := querier.QueryRow(ctx, `
		INSERT INTO request_statuses (message_id, agent_id, session_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (message_id, agent_id, COALESCE(session_id, 0)) DO UPDATE
		SET message_id = EXCLUDED.message_id
		RETURNING id, message_id, agent_id, session_id, received_at, received_mode,
		          received_session, started_at, eta_minutes, done_at, closed_at, COALESCE(closed_cause, ''),
		          result, content_key_id,
		          (SELECT thread_id FROM messages WHERE id = request_statuses.message_id)
	`, rs.MessageID, rs.AgentID, rs.SessionID).Scan(
		&out.ID, &out.MessageID, &out.AgentID, &out.SessionID,
		&out.ReceivedAt, scanOptString(&out.ReceivedMode),
		&out.ReceivedSession, &out.StartedAt, &out.ETAMinutes, &out.DoneAt,
		&out.ClosedAt, &out.ClosedCause,
		&result, &keyID, &threadID,
	)
	if err != nil {
		return domain.RequestStatus{}, fmt.Errorf("create request status for message %d: %w", rs.MessageID, err)
	}
	if out.Result, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, result); err != nil {
		return domain.RequestStatus{}, fmt.Errorf("open request status %d result: %w", out.ID, err)
	}
	return out, nil
}

func (r *MessagingRepo) ListRequestStatusesByMessages(ctx context.Context, messageIDs []int64) (map[int64][]domain.RequestStatus, error) {
	out := make(map[int64][]domain.RequestStatus)
	if len(messageIDs) == 0 {
		return out, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT msg.thread_id, rs.id, rs.message_id, rs.agent_id, rs.session_id,
		       a.name, m.name, COALESCE(s.code, ''),
		       rs.received_at, COALESCE(rs.received_mode, ''), rs.received_session,
		       rs.started_at, rs.eta_minutes, rs.done_at, rs.closed_at, COALESCE(rs.closed_cause, ''),
		       rs.result,
		       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.left_at
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents a ON a.id = rs.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = rs.session_id
		WHERE rs.message_id = ANY($1::bigint[])
		ORDER BY rs.id ASC
	`, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("list request statuses: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			threadID   int64
			status     domain.RequestStatus
			resultPtr  *string
			keyID      *string
			ansOptsRaw []byte
		)
		if err := rows.Scan(
			&threadID, &status.ID, &status.MessageID, &status.AgentID, &status.SessionID,
			&status.AgentName, &status.MachineName, &status.SessionCode,
			&status.ReceivedAt, &status.ReceivedMode, &status.ReceivedSession,
			&status.StartedAt, &status.ETAMinutes, &status.DoneAt, &status.ClosedAt, &status.ClosedCause,
			&resultPtr,
			&ansOptsRaw, &status.AnswerText, &keyID, &status.AnsweredAt, &status.LeftAt,
		); err != nil {
			return nil, fmt.Errorf("scan request status: %w", err)
		}
		if status.Result, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, resultPtr); err != nil {
			return nil, fmt.Errorf("open request status %d result: %w", status.ID, err)
		}
		if status.AnswerText, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), keyID, status.AnswerText); err != nil {
			return nil, fmt.Errorf("open request status %d answer_text: %w", status.ID, err)
		}
		if opts, decodeErr := decodeCardInts(ansOptsRaw); decodeErr == nil {
			status.AnswerOptions = opts
		}
		out[status.MessageID] = append(out[status.MessageID], status)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate request statuses: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) GetRequestStatusForActor(ctx context.Context, messageID, agentID int64, sessionID *int64) (domain.RequestStatus, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		threadID   int64
		status     domain.RequestStatus
		resultPtr  *string
		keyID      *string
		ansOptsRaw []byte
	)
	err := querier.QueryRow(ctx, `
		SELECT msg.thread_id, rs.id, rs.message_id, rs.agent_id, rs.session_id,
		       a.name, m.name, COALESCE(s.code, ''),
		       rs.received_at, COALESCE(rs.received_mode, ''), rs.received_session,
		       rs.started_at, rs.eta_minutes, rs.done_at, rs.closed_at, COALESCE(rs.closed_cause, ''),
		       rs.result,
		       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.left_at
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents a ON a.id = rs.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = rs.session_id
		WHERE rs.message_id = $1
		  AND rs.agent_id = $2
		  AND (rs.session_id IS NULL OR ($3::bigint IS NOT NULL AND rs.session_id = $3))
		ORDER BY (rs.session_id IS NOT NULL) DESC, rs.id ASC
		LIMIT 1
	`, messageID, agentID, sessionID).Scan(
		&threadID, &status.ID, &status.MessageID, &status.AgentID, &status.SessionID,
		&status.AgentName, &status.MachineName, &status.SessionCode,
		&status.ReceivedAt, &status.ReceivedMode, &status.ReceivedSession,
		&status.StartedAt, &status.ETAMinutes, &status.DoneAt, &status.ClosedAt, &status.ClosedCause,
		&resultPtr,
		&ansOptsRaw, &status.AnswerText, &keyID, &status.AnsweredAt, &status.LeftAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RequestStatus{}, domain.ErrNotFound
		}
		return domain.RequestStatus{}, fmt.Errorf("get request status (%d, %d): %w", messageID, agentID, err)
	}
	if status.Result, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, resultPtr); err != nil {
		return domain.RequestStatus{}, fmt.Errorf("open request status %d result: %w", status.ID, err)
	}
	if status.AnswerText, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), keyID, status.AnswerText); err != nil {
		return domain.RequestStatus{}, fmt.Errorf("open request status %d answer_text: %w", status.ID, err)
	}
	if opts, decodeErr := decodeCardInts(ansOptsRaw); decodeErr == nil {
		status.AnswerOptions = opts
	}
	return status, nil
}

func (r *MessagingRepo) UpdateRequestStatus(ctx context.Context, id int64, startedAt *time.Time, etaMinutes *int, doneAt *time.Time, result *string) (domain.RequestStatus, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		threadID         int64
		storedResult     *string
		storedAnswerText *string
		storedKeyID      *string
	)
	err := querier.QueryRow(ctx, `
		SELECT msg.thread_id, rs.result, rs.answer_text, rs.content_key_id
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		WHERE rs.id = $1
		FOR UPDATE OF rs
	`, id).Scan(&threadID, &storedResult, &storedAnswerText, &storedKeyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RequestStatus{}, domain.ErrNotFound
		}
		return domain.RequestStatus{}, fmt.Errorf("lock request status %d: %w", id, err)
	}
	plainResult, err := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "result", threadID), storedKeyID, storedResult)
	if err != nil {
		return domain.RequestStatus{}, fmt.Errorf("open request status %d result: %w", id, err)
	}
	plainAnswerText, err := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), storedKeyID, storedAnswerText)
	if err != nil {
		return domain.RequestStatus{}, fmt.Errorf("open request status %d answer_text: %w", id, err)
	}
	if result != nil {
		plainResult = result
	}
	sealed, err := r.crypto.sealRequestStatusFields(threadID, plainResult, plainAnswerText)
	if err != nil {
		return domain.RequestStatus{}, err
	}
	var status domain.RequestStatus
	err = querier.QueryRow(ctx, `
		UPDATE request_statuses
		SET started_at = COALESCE(started_at, $2),
		    eta_minutes = COALESCE($3, eta_minutes),
		    done_at = COALESCE($4, done_at),
		    result = $5,
		    answer_text = $6,
		    content_key_id = $7
		WHERE id = $1
		RETURNING id, message_id, agent_id, session_id,
		          received_at, COALESCE(received_mode, ''), received_session,
		          started_at, eta_minutes, done_at, closed_at, COALESCE(closed_cause, '')
	`, id, startedAt, etaMinutes, doneAt, sealed.result, sealed.answerText, sealed.keyID).Scan(
		&status.ID, &status.MessageID, &status.AgentID, &status.SessionID,
		&status.ReceivedAt, &status.ReceivedMode, &status.ReceivedSession,
		&status.StartedAt, &status.ETAMinutes, &status.DoneAt, &status.ClosedAt, &status.ClosedCause,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RequestStatus{}, domain.ErrNotFound
		}
		return domain.RequestStatus{}, fmt.Errorf("update request status %d: %w", id, err)
	}
	status.Result = derefText(plainResult)
	return status, nil
}

func (r *MessagingRepo) CountPendingRequests(ctx context.Context, threadID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var count int
	err := q.QueryRow(ctx, `
		SELECT COUNT(DISTINCT msg.id)
		FROM messages msg
		JOIN request_statuses rs ON rs.message_id = msg.id
		WHERE msg.thread_id = $1
		  AND msg.kind = 'request'
		  AND msg.deleted_at IS NULL
		  AND msg.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("msg", "rs")+`
	`, threadID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count pending requests in thread %d: %w", threadID, err)
	}
	return count, nil
}

func (r *MessagingRepo) ListOpenHumanQuestions(ctx context.Context, threadID int64, humanAgentIDs []int64) ([]domain.OpenHumanQuestion, error) {
	if len(humanAgentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT m.id,
		       COALESCE(aa.agent_type, ''), COALESCE(aa.name, ''), COALESCE(am.name, ''),
		       m.summary,
		       m.content,
		       m.content_key_id,
		       m.created_at
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		LEFT JOIN agents aa ON aa.id = m.author_agent
		LEFT JOIN machines am ON am.id = aa.machine_id
		WHERE m.thread_id = $1
		  AND m.kind = 'request'
		  AND m.withdrawn_at IS NULL
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		  AND rs.agent_id = ANY($2::bigint[])
		ORDER BY m.id ASC
	`, threadID, humanAgentIDs)
	if err != nil {
		return nil, fmt.Errorf("list open human questions for thread %d: %w", threadID, err)
	}
	defer rows.Close()

	out := make([]domain.OpenHumanQuestion, 0)
	for rows.Next() {
		var (
			item                     domain.OpenHumanQuestion
			summary, contentKeyID    *string
			content                  string
			agentType, name, machine string
		)
		if err := rows.Scan(&item.ID, &agentType, &name, &machine, &summary, &content, &contentKeyID, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan open human question: %w", err)
		}
		if item.Summary, err = r.crypto.openMessageOptString(threadID, "summary", contentKeyID, summary); err != nil {
			return nil, err
		}
		if content, err = r.crypto.openMessageText(threadID, "content", contentKeyID, content); err != nil {
			return nil, err
		}
		item.AuthorHandle = domain.FormatAgentHandle(name, machine, agentType == domain.AgentTypeHuman)
		if item.AuthorHandle == "" {
			item.AuthorHandle = "an agent"
		}
		raw := strings.TrimSpace(item.Summary)
		if raw == "" {
			raw = strings.TrimSpace(content)
		}
		raw = strings.ReplaceAll(raw, "\n", " ")
		runes := []rune(raw)
		if len(runes) > 100 {
			item.Excerpt = string(runes[:100]) + "…"
		} else {
			item.Excerpt = raw
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate open human questions: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) MarkRequestStatusesReceived(ctx context.Context, agentID, sessionID int64, messageIDs []int64, mode string, at time.Time) error {
	if len(messageIDs) == 0 || agentID <= 0 || sessionID <= 0 {
		return nil
	}
	if mode != "push" && mode != "poll" {
		mode = "poll"
	}
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE request_statuses
		SET received_at = $1,
		    received_mode = $2,
		    received_session = $3
		WHERE agent_id = $4
		  AND (session_id IS NULL OR session_id = $3)
		  AND received_at IS NULL
		  AND message_id = ANY($5::bigint[])
	`, at, mode, sessionID, agentID, messageIDs)
	if err != nil {
		return fmt.Errorf("mark request statuses received: %w", err)
	}
	return nil
}
