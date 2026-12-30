package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

// ShareAttachment links an attachment to a message that did not upload it.
func (r *ContentRepo) ShareAttachment(ctx context.Context, messageID, attID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		INSERT INTO message_files (message_id, attachment_id, position)
		VALUES ($1, $2, 1)
	`, messageID, attID); err != nil {
		return fmt.Errorf("share attachment %d on message %d: %w", attID, messageID, err)
	}
	return nil
}

func (r *ContentRepo) GetAttachment(ctx context.Context, threadID, attID int64) (domain.Attachment, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		out         domain.Attachment
		archivedBy  *string
		sessionCode *string
		sessionRole *string
	)
	err := q.QueryRow(ctx, `
		SELECT
			att.id, att.thread_id, `+uploadMessageSQL+`, att.name, att.content_type,
			att.size_bytes, att.sha256, att.object_key, att.content_key_id,
			att.created_by, att.created_session, att.created_at, att.archived_at, att.archived_by,
			a.name, m.name, a.agent_type, a.repo,
			s.code, s.role
		FROM attachments att
		JOIN agents a ON a.id = att.created_by
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = att.created_session
		WHERE att.id = $2
		  AND (
			att.thread_id = $1
			OR EXISTS (
				SELECT 1
				FROM blocks b
				JOIN deck_threads dt ON dt.deck_id = b.deck_id
				WHERE b.attachment_id = att.id
				  AND dt.thread_id = $1
			)
			OR EXISTS (
				SELECT 1
				FROM message_files shared
				JOIN messages msg ON msg.id = shared.message_id
				WHERE shared.attachment_id = att.id
				  AND msg.thread_id = $1
				  AND msg.deleted_at IS NULL
				  AND msg.archived_at IS NULL
			)
		  )
	`, threadID, attID).Scan(
		&out.ID, &out.ThreadID, &out.MessageID, &out.Name, &out.ContentType,
		&out.SizeBytes, &out.SHA256, &out.ObjectKey, &out.ContentKeyID,
		&out.CreatedBy, &out.CreatedSession, &out.CreatedAt, &out.ArchivedAt, &archivedBy,
		&out.Author.Name, &out.Author.Machine, &out.Author.AgentType, &out.Author.Repo,
		&sessionCode, &sessionRole,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Attachment{}, domain.ErrNotFound
		}
		return domain.Attachment{}, fmt.Errorf("get attachment (%d, %d): %w", threadID, attID, err)
	}
	out.Author.AgentID = out.CreatedBy
	out.Author.SessionID = out.CreatedSession
	if sessionCode != nil {
		out.Author.SessionCode = *sessionCode
	}
	if sessionRole != nil {
		out.Author.SessionRole = *sessionRole
	}
	if archivedBy != nil {
		out.ArchivedBy = *archivedBy
	}
	return out, nil
}
