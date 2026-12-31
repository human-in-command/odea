package postgres

// MessagingRepo messages: creation, files, listing, replies, conduct reads,
// reactions, decisions and breadcrumbs.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"time"
)

func (r *MessagingRepo) CreateMessage(ctx context.Context, m domain.Message) (domain.Message, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		eventParam   any
		displayParam any
	)
	if m.Event != "" {
		eventParam = m.Event
	}
	if m.Display != "" {
		displayParam = m.Display
	}
	var confidencesParam, stakesParam any
	if len(m.Confidences) > 0 {
		raw, err := json.Marshal(m.Confidences)
		if err != nil {
			return domain.Message{}, fmt.Errorf("encode confidences of message in thread %d: %w", m.ThreadID, err)
		}
		confidencesParam = raw
	}
	if m.Stakes != "" {
		stakesParam = string(m.Stakes)
	}

	silent := domain.IsSilentSystemMessage(m.Kind, m.Event, m.EventData)
	answerMode := string(m.AnswerMode.Effective())
	urgency := string(m.Urgency)
	if urgency == "" {
		urgency = string(apiv3.QuestionUrgencyNormal)
	}
	sealed, err := r.crypto.sealMessageFields(messageContentInput{
		threadID:    m.ThreadID,
		ownerUserID: m.OwnerUserID,
		teamID:      m.TeamID,
		kind:        m.Kind,
		content:     m.Content,
		summary:     nonEmptyStringPtr(m.Summary),
		options:     m.Options,
		eventData:   m.EventData,
	})
	if err != nil {
		return domain.Message{}, err
	}
	var id int64
	// project_id copies the posting session's repository only when the domain asks
	// for it (a card with a confidence); the session is read in the same statement.
	err = q.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			author_agent, author_session, caused_by_agent, caused_by_session,
			content, summary, reply_to, reply_to_defaulted,
			for_agent, for_session, viewing_doc,
			event, event_data, display, options, recommended, created_at,
			confidences, stakes, project_id, reply_to_attachment_id, silent, answer_mode,
			content_key_id, search_marks, urgency, expires_at
		)
		VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8,
			$9, $10, $11, $12,
			$13, $14, $15,
			$16, $17, $18, $19, $20, $21,
			$22, $23,
			CASE WHEN $24::boolean THEN (SELECT s.repository_id FROM sessions s WHERE s.id = $6) END,
			$25, $26, $27,
			$28, $29, $30, $31
		)
		RETURNING id
	`, m.ThreadID, m.OwnerUserID, m.TeamID, m.Kind,
		m.AuthorAgent, m.AuthorSession, m.CausedByAgent, m.CausedBySession,
		sealed.content, sealed.summary, m.ReplyTo, m.ReplyToDefaulted,
		m.ForAgent, m.ForSession, m.ViewingDoc,
		eventParam, sealed.eventData, displayParam, sealed.options, m.Recommended, m.CreatedAt,
		confidencesParam, stakesParam, m.ProjectFromSession,
		m.ReplyToFile, silent, answerMode,
		sealed.contentKeyID, sealed.searchMarks, urgency, m.ExpiresAt,
	).Scan(&id)
	if err != nil {
		return domain.Message{}, fmt.Errorf("insert message in thread %d: %w", m.ThreadID, err)
	}
	return r.GetMessage(ctx, id)
}

func (r *MessagingRepo) AttachFilesToMessage(
	ctx context.Context,
	threadID, messageID, authorAgentID int64,
	isOperator bool,
	attachmentIDs []int64,
) ([]domain.MessageFile, error) {
	if len(attachmentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	files := make([]domain.MessageFile, 0, len(attachmentIDs))
	for i, attID := range attachmentIDs {
		var (
			id           int64
			attThreadID  int64
			name         string
			contentKeyID *string
			contentType  string
			sizeBytes    int64
			createdBy    int64
			archivedAt   *time.Time
		)
		err := q.QueryRow(ctx, `
			SELECT id, thread_id, name, content_key_id, content_type, size_bytes, created_by, archived_at
			FROM attachments
			WHERE id = $1
			FOR UPDATE
		`, attID).Scan(&id, &attThreadID, &name, &contentKeyID, &contentType, &sizeBytes, &createdBy, &archivedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, domain.InvalidInput(
					apiv3.CodeFileNotAttachable,
					fmt.Sprintf("Attachment %d was not found.", attID),
					"Upload the file to this thread first and pass its attachment ID.",
				)
			}
			return nil, fmt.Errorf("lock attachment %d: %w", attID, err)
		}
		if attThreadID != threadID {
			return nil, domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				fmt.Sprintf("Attachment %d belongs to another thread.", attID),
				"Only attach files uploaded to the same thread.",
			)
		}
		if archivedAt != nil {
			return nil, domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				fmt.Sprintf("Attachment %d is archived and cannot be attached.", attID),
				"Restore the file or upload a new one before attaching it.",
			)
		}
		if !isOperator && createdBy != authorAgentID {
			return nil, domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				fmt.Sprintf("Attachment %d was uploaded by another agent.", attID),
				"Only attach files that you uploaded yourself.",
			)
		}
		var alreadyLinked bool
		if err := q.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM message_files mf
				JOIN messages msg ON msg.id = mf.message_id
				WHERE mf.attachment_id = $1 AND msg.thread_id = $2
			)
		`, attID, threadID).Scan(&alreadyLinked); err != nil {
			return nil, fmt.Errorf("check message_files for attachment %d: %w", attID, err)
		}
		if alreadyLinked {
			return nil, domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				fmt.Sprintf("Attachment %d is already carried by another message.", attID),
				"Each uploaded file can only be attached to one message.",
			)
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO message_files (message_id, attachment_id, position)
			VALUES ($1, $2, $3)
		`, messageID, attID, i+1); err != nil {
			return nil, fmt.Errorf("insert message_files (%d, %d): %w", messageID, attID, err)
		}
		files = append(files, domain.MessageFile{
			ID:           id,
			ThreadID:     attThreadID,
			Name:         name,
			ContentType:  contentType,
			SizeBytes:    sizeBytes,
			ContentKeyID: contentKeyID,
			Archived:     false,
		})
	}
	return files, nil
}

func (r *MessagingRepo) ListMessageFiles(ctx context.Context, messageIDs []int64) (map[int64][]domain.MessageFile, error) {
	out := make(map[int64][]domain.MessageFile)
	if len(messageIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT mf.message_id, att.id, att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id, att.archived_at IS NOT NULL
		FROM message_files mf
		JOIN attachments att ON att.id = mf.attachment_id
		WHERE mf.message_id = ANY($1::bigint[])
		ORDER BY mf.message_id ASC, mf.position ASC, att.id ASC
	`, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("list message files: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var msgID int64
		var f domain.MessageFile
		if err := rows.Scan(&msgID, &f.ID, &f.ThreadID, &f.Name, &f.ContentType, &f.SizeBytes, &f.ContentKeyID, &f.Archived); err != nil {
			return nil, fmt.Errorf("scan message file: %w", err)
		}
		out[msgID] = append(out[msgID], f)
	}
	return out, rows.Err()
}

func (r *MessagingRepo) GetMessage(ctx context.Context, messageID int64) (domain.Message, error) {
	q := QuerierFromContext(ctx, r.pool)
	return scanMessage(q.QueryRow(ctx, messageSelect+` WHERE msg.id = $1`, messageID), r.crypto)
}

func (r *MessagingRepo) ListMessages(ctx context.Context, filter domain.MessageFilter) ([]domain.Message, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	limit := filter.Limit
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	if limit > apiv3.PageLimitMax+1 {
		limit = apiv3.PageLimitMax + 1
	}

	const baseWhere = `
		WHERE msg.thread_id = $1
		  AND msg.id >= $2
	`
	var total int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM messages msg `+baseWhere,
		filter.ThreadID, filter.ReadsFrom,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count messages in thread %d: %w", filter.ThreadID, err)
	}

	orderClause := `ORDER BY msg.id ASC`
	if filter.BeforeID > 0 {
		orderClause = `ORDER BY msg.id DESC`
	}

	rows, err := q.Query(ctx, messageSelect+baseWhere+`
		  AND ($3::bigint = 0 OR msg.id > $3)
		  AND ($4::bigint = 0 OR msg.id < $4)
		`+orderClause+`
		LIMIT $5
	`, filter.ThreadID, filter.ReadsFrom, filter.AfterID, filter.BeforeID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list messages in thread %d: %w", filter.ThreadID, err)
	}
	defer rows.Close()

	out := make([]domain.Message, 0)
	for rows.Next() {
		item, err := scanMessage(rows, r.crypto)
		if err != nil {
			return nil, 0, err
		}
		if item.ArchivedAt != nil && !filter.IncludeHidden {
			item.Content = ""
			item.Summary = ""
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate messages: %w", err)
	}
	if filter.BeforeID > 0 && len(out) > 1 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, total, nil
}

func (r *MessagingRepo) GetDefaultReplyTo(ctx context.Context, threadID, authorAgentID, readsFrom, receivedUpto int64) (*int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var id int64
	err := q.QueryRow(ctx, `
		SELECT id
		FROM messages
		WHERE thread_id = $1
		  AND id >= $2
		  AND author_agent IS NOT NULL
		  AND author_agent <> $3
		  AND deleted_at IS NULL
		  AND ($4::bigint = 0 OR id <= $4)
		ORDER BY id DESC
		LIMIT 1
	`, threadID, readsFrom, authorAgentID, receivedUpto).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("default reply_to for thread %d: %w", threadID, err)
	}
	return &id, nil
}

func (r *MessagingRepo) ListRecentMessagesForConduct(ctx context.Context, threadID int64, limit int) ([]domain.ConductRecentMessage, error) {
	if limit <= 0 {
		limit = 20
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT m.id, m.kind, m.author_agent, m.author_session,
		       m.content, COALESCE(m.event, ''), m.options, m.content_key_id,
		       EXISTS (
		           SELECT 1
		           FROM request_statuses rs
		           JOIN agents ra ON ra.id = rs.agent_id
		           WHERE rs.message_id = m.id
		             AND ra.agent_type = 'human'
		       ) AS for_human,
		       m.created_at
		FROM messages m
		WHERE m.thread_id = $1
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		ORDER BY m.id DESC
		LIMIT $2
	`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent messages for conduct on thread %d: %w", threadID, err)
	}
	defer rows.Close()

	out := make([]domain.ConductRecentMessage, 0, limit)
	for rows.Next() {
		var (
			m            domain.ConductRecentMessage
			contentKeyID *string
		)
		if err := rows.Scan(
			&m.ID, &m.Kind, &m.AuthorAgent, &m.AuthorSession,
			&m.Content, &m.Event, &m.Options, &contentKeyID, &m.ForHuman, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan conduct recent message: %w", err)
		}
		if m.Content, err = r.crypto.openMessageText(threadID, "content", contentKeyID, m.Content); err != nil {
			return nil, err
		}
		if m.Options, err = r.crypto.openMessageJSON(threadID, "options", contentKeyID, m.Options); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate conduct recent messages: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) CountNonSystemMessagesSince(ctx context.Context, threadID int64, since time.Time) (int, error) {
	return countNonSystemMessagesSince(ctx, QuerierFromContext(ctx, r.pool), threadID, since)
}

func countNonSystemMessagesSince(ctx context.Context, querier Querier, threadID int64, since time.Time) (int, error) {
	var count int
	err := querier.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM messages
		WHERE thread_id = $1
		  AND created_at > $2
		  AND kind <> 'system'
		  AND deleted_at IS NULL
		  AND archived_at IS NULL
	`, threadID, since).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count non-system messages since review for thread %d: %w", threadID, err)
	}
	return count, nil
}

// CountGoalRemindersSince counts the stale goal reminders recorded for the
// thread since its goal was last reviewed.
func (r *MessagingRepo) CountGoalRemindersSince(ctx context.Context, threadID int64, since time.Time) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var n int
	err := q.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM conduct_events
		WHERE thread_id = $1
		  AND rule = $2
		  AND outcome = $3
		  AND at >= $4
	`, threadID, string(domain.ConductRuleGoalStale), domain.ConductOutcomeReminded, since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count goal reminders for thread %d: %w", threadID, err)
	}
	return n, nil
}

func (r *MessagingRepo) AnsweredAuthorType(ctx context.Context, threadID int64, messageID *int64) (string, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var agentType string
	err := querier.QueryRow(ctx, `
		SELECT COALESCE(a.agent_type, '')
		FROM messages msg
		LEFT JOIN agents a ON a.id = msg.author_agent
		WHERE msg.thread_id = $1
		  AND CASE WHEN $2::bigint IS NULL
		      THEN msg.kind <> $3 AND msg.deleted_at IS NULL AND msg.archived_at IS NULL
		      ELSE msg.id = $2 END
		ORDER BY msg.id DESC
		LIMIT 1
	`, threadID, messageID, domain.MessageKindSystem).Scan(&agentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read answered author of thread %d: %w", threadID, err)
	}
	return agentType, nil
}

func (r *MessagingRepo) AddReaction(ctx context.Context, rx domain.Reaction) (domain.Reaction, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.Reaction
	var err error
	if rx.SessionID != nil {
		err = q.QueryRow(ctx, `
			INSERT INTO reactions (message_id, thread_id, user_id, agent_id, session_id, emoji, created_at)
			VALUES ($1, $2, NULL, $3, $4, $5, $6)
			ON CONFLICT (message_id, session_id, emoji) WHERE session_id IS NOT NULL DO NOTHING
			RETURNING id, message_id, thread_id, user_id, agent_id, session_id, emoji, created_at
		`, rx.MessageID, rx.ThreadID, rx.AgentID, rx.SessionID, rx.Emoji, rx.CreatedAt).Scan(
			&out.ID, &out.MessageID, &out.ThreadID, &out.UserID, &out.AgentID, &out.SessionID, &out.Emoji, &out.CreatedAt,
		)
	} else {
		err = q.QueryRow(ctx, `
			INSERT INTO reactions (message_id, thread_id, user_id, agent_id, session_id, emoji, created_at)
			VALUES ($1, $2, $3, $4, NULL, $5, $6)
			ON CONFLICT (message_id, user_id, emoji) WHERE user_id IS NOT NULL DO NOTHING
			RETURNING id, message_id, thread_id, user_id, agent_id, session_id, emoji, created_at
		`, rx.MessageID, rx.ThreadID, rx.UserID, rx.AgentID, rx.Emoji, rx.CreatedAt).Scan(
			&out.ID, &out.MessageID, &out.ThreadID, &out.UserID, &out.AgentID, &out.SessionID, &out.Emoji, &out.CreatedAt,
		)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return rx, false, nil
		}
		return domain.Reaction{}, false, fmt.Errorf("add reaction on message %d: %w", rx.MessageID, err)
	}
	return out, true, nil
}

func (r *MessagingRepo) RemoveReaction(ctx context.Context, messageID int64, userID *int64, sessionID *int64, emoji string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		tag interface{ RowsAffected() int64 }
		err error
	)
	if sessionID != nil {
		tag, err = q.Exec(ctx, `
			DELETE FROM reactions
			WHERE message_id = $1 AND session_id = $2 AND emoji = $3
		`, messageID, *sessionID, emoji)
	} else if userID != nil {
		tag, err = q.Exec(ctx, `
			DELETE FROM reactions
			WHERE message_id = $1 AND user_id = $2 AND emoji = $3
		`, messageID, *userID, emoji)
	} else {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("remove reaction on message %d: %w", messageID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *MessagingRepo) ListReactionsByMessages(ctx context.Context, messageIDs []int64) (map[int64][]domain.Reaction, error) {
	out := make(map[int64][]domain.Reaction)
	if len(messageIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT rx.id, rx.message_id, rx.thread_id, rx.user_id, rx.agent_id, rx.session_id,
		       a.name, m.name, COALESCE(s.code, ''), rx.emoji, rx.created_at
		FROM reactions rx
		JOIN agents a ON a.id = rx.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = rx.session_id
		WHERE rx.message_id = ANY($1::bigint[])
		ORDER BY rx.created_at ASC, rx.id ASC
	`, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("list reactions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var rx domain.Reaction
		if err := rows.Scan(
			&rx.ID, &rx.MessageID, &rx.ThreadID, &rx.UserID, &rx.AgentID, &rx.SessionID,
			&rx.AgentName, &rx.MachineName, &rx.SessionCode, &rx.Emoji, &rx.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan reaction: %w", err)
		}
		out[rx.MessageID] = append(out[rx.MessageID], rx)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reactions: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) CreateDecision(ctx context.Context, d domain.Decision) (domain.Decision, error) {
	querier := QuerierFromContext(ctx, r.pool)
	sealed, err := r.crypto.sealDecisionForThread(ctx, querier, d.ThreadID, d.Text)
	if err != nil {
		return domain.Decision{}, err
	}
	var out domain.Decision
	err = querier.QueryRow(ctx, `
		INSERT INTO decisions (thread_id, kind, text, said_by_human, author_agent, session_id, message_id, created_at, content_key_id, search_marks)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, thread_id, kind, said_by_human, author_agent, session_id, message_id, created_at
	`, d.ThreadID, d.Kind, sealed.text, d.SaidByHuman, d.AuthorAgent, d.SessionID, d.MessageID, d.CreatedAt, sealed.keyID, sealed.searchMarks).Scan(
		&out.ID, &out.ThreadID, &out.Kind, &out.SaidByHuman,
		&out.AuthorAgent, &out.SessionID, &out.MessageID, &out.CreatedAt,
	)
	if err != nil {
		return domain.Decision{}, fmt.Errorf("create decision in thread %d: %w", d.ThreadID, err)
	}
	out.Text = d.Text
	return out, nil
}

func (r *MessagingRepo) CreateBreadcrumb(ctx context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	querier := QuerierFromContext(ctx, r.pool)
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, b.ToAgent, b.ThreadID, b.Line)
	if err != nil {
		return domain.Breadcrumb{}, err
	}
	var out domain.Breadcrumb
	err = querier.QueryRow(ctx, `
		INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, from_agent, created_at, to_session, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, to_agent, thread_id, kind, from_agent, created_at, to_session
	`, b.ToAgent, b.ThreadID, b.Kind, storedLine, b.FromAgent, b.CreatedAt, b.ToSession, keyID).Scan(
		&out.ID, &out.ToAgent, &out.ThreadID, &out.Kind,
		&out.FromAgent, &out.CreatedAt, &out.ToSession,
	)
	if err != nil {
		return domain.Breadcrumb{}, fmt.Errorf("create breadcrumb for agent %d: %w", b.ToAgent, err)
	}
	out.Line = b.Line
	return out, nil
}

func (r *MessagingRepo) DoneSessionChain(ctx context.Context, sessionID int64) ([]domain.SessionChainLink, error) {
	return doneSessionChain(ctx, QuerierFromContext(ctx, r.pool), sessionID)
}
