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
	_ messagingports.ThreadMessagesContextRepository = (*MessagingRepo)(nil)
	_ messagingports.MessagePayloadDataRepository    = (*MessagingRepo)(nil)
)

func (r *MessagingRepo) GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error) {
	var tidPtr *int64
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT team_id FROM threads WHERE id = $1`, threadID).Scan(&tidPtr); err != nil {
		return nil, err
	}
	return tidPtr, nil
}

func (r *MessagingRepo) ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT agent_id FROM thread_participants WHERE thread_id = $1
			UNION
			SELECT target_agent_id FROM pending_agent_invites WHERE thread_id = $1
			UNION
			SELECT agent_id FROM reactions WHERE thread_id = $1
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var aid int64
		if rows.Scan(&aid) == nil && aid > 0 {
			out = append(out, aid)
		}
	}
	return out, nil
}

func (r *MessagingRepo) GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error) {
	var name string
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
			SELECT COALESCE(tm.name, '')
			FROM threads t
			LEFT JOIN teams tm ON tm.id = t.team_id
			WHERE t.id = $1 AND t.scope = 'team'
		`, threadID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("load team name for thread %d: %w", threadID, err)
	}
	return name, nil
}

func (r *MessagingRepo) ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageAttachmentRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT att.id, att.thread_id, mf.message_id, att.name, att.content_type, att.size_bytes, att.content_key_id, att.archived_at,
		       (SELECT b.deck_id FROM blocks b WHERE b.thread_id = att.thread_id AND b.attachment_id = att.id ORDER BY b.id ASC LIMIT 1) AS deck_id
		FROM message_files mf
		JOIN attachments att ON att.id = mf.attachment_id
		WHERE mf.message_id = ANY($1::bigint[]) AND mf.upload
	`, msgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.MessageAttachmentRaw
	for rows.Next() {
		var row messagingports.MessageAttachmentRaw
		if err := rows.Scan(&row.AttID, &row.ThreadID, &row.MsgID, &row.AttName, &row.AttType, &row.SizeBytes, &row.ContentKeyID, &row.ArchivedAt, &row.DeckID); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageFileRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT mf.message_id, att.id, att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id, att.archived_at IS NOT NULL
		FROM message_files mf
		JOIN attachments att ON att.id = mf.attachment_id
		WHERE mf.message_id = ANY($1::bigint[])
		ORDER BY mf.message_id ASC, mf.position ASC, att.id ASC
	`, msgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.MessageFileRaw
	for rows.Next() {
		var row messagingports.MessageFileRaw
		if err := rows.Scan(&row.MsgID, &row.AttID, &row.ThreadID, &row.AttName, &row.AttType, &row.SizeBytes, &row.ContentKeyID, &row.Archived); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]messagingports.MessageExtraRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, thread_id, content_key_id, reply_to_defaulted,
		       CASE WHEN deleted_at IS NULL THEN evidence ELSE NULL END,
		       CASE WHEN deleted_at IS NULL THEN secret_like ELSE NULL END,
		       CASE WHEN deleted_at IS NULL THEN options ELSE NULL END,
		       CASE WHEN deleted_at IS NULL THEN recommended ELSE NULL END,
		       deleted_at, deleted_by, deleted_reason, archived_at, archived_by,
		       withdrawn_at, for_agent, for_session, event_data, display,
		       CASE WHEN deleted_at IS NULL THEN confidences ELSE NULL END,
		       CASE WHEN deleted_at IS NULL THEN COALESCE(stakes, '') ELSE '' END,
		       answer_mode, urgency, expires_at, expired_at,
		       `+automaticAnswerSQL("messages.id")+`
		FROM messages
		WHERE id = ANY($1::bigint[])
	`, msgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.MessageExtraRaw
	for rows.Next() {
		var (
			row          messagingports.MessageExtraRaw
			threadID     int64
			contentKeyID *string
			answerMode   string
			urgency      string
		)
		if err := rows.Scan(
			&row.ID, &threadID, &contentKeyID, &row.ReplyToDefaulted, &row.EvRaw, &row.SecRaw, &row.OptRaw, &row.Recommended,
			&row.DeletedAt, &row.DeletedBy, &row.DeletedReason, &row.HiddenAt, &row.HiddenBy,
			&row.WithdrawnAt, &row.ForAgent, &row.ForSession, &row.EvtRaw, &row.Display,
			&row.ConfidencesRaw, &row.Stakes, &answerMode, &urgency, &row.ExpiresAt, &row.ExpiredAt, &row.IsAutomaticAnswer,
		); err != nil {
			return nil, fmt.Errorf("scan message extras: %w", err)
		}
		if row.EvRaw, err = r.crypto.openMessageJSON(threadID, "evidence", contentKeyID, row.EvRaw); err != nil {
			return nil, err
		}
		if row.OptRaw, err = r.crypto.openMessageJSON(threadID, "options", contentKeyID, row.OptRaw); err != nil {
			return nil, err
		}
		if row.DeletedReason, err = r.crypto.openMessageOptText(threadID, "deleted_reason", contentKeyID, row.DeletedReason); err != nil {
			return nil, err
		}
		if row.EvtRaw, err = r.crypto.openMessageEventData(threadID, contentKeyID, row.EvtRaw); err != nil {
			return nil, err
		}
		row.AnswerMode = apiv3.QuestionAnswerMode(answerMode).Effective()
		row.Urgency = apiv3.QuestionUrgency(urgency)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate message extras: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadSecretMeta(ctx context.Context, threadID int64) ([]messagingports.MessageSecretMetaRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT message_id, recipient_count, received_count, erased_at, erased_reason, expires_at
		FROM secrets
		WHERE thread_id = $1 AND message_id IS NOT NULL
	`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.MessageSecretMetaRaw
	for rows.Next() {
		var row messagingports.MessageSecretMetaRaw
		if rows.Scan(&row.MsgID, &row.RecCnt, &row.GotCnt, &row.ErasedAt, &row.ErasedReason, &row.ExpiresAt) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT rx.id, rx.message_id, rx.thread_id, rx.user_id, rx.agent_id, rx.session_id,
			       a.name, m.name, COALESCE(s.code, ''), rx.emoji, rx.created_at
			FROM reactions rx
			JOIN agents a ON a.id = rx.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN sessions s ON s.id = rx.session_id
			WHERE rx.thread_id = $1
			ORDER BY rx.created_at ASC, rx.id ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Reaction
	for rows.Next() {
		var rx domain.Reaction
		if rows.Scan(
			&rx.ID, &rx.MessageID, &rx.ThreadID, &rx.UserID, &rx.AgentID, &rx.SessionID,
			&rx.AgentName, &rx.MachineName, &rx.SessionCode, &rx.Emoji, &rx.CreatedAt,
		) == nil {
			out = append(out, rx)
		}
	}
	return out, nil
}
