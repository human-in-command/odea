package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadMetadataActionsRepository = (*MessagingRepo)(nil)
	_ messagingports.MessageHideRepository           = (*MessagingRepo)(nil)
)

func (r *MessagingRepo) GetThreadRenameInfo(ctx context.Context, threadID int64) (messagingports.ThreadRenameInfo, error) {
	var info messagingports.ThreadRenameInfo
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT COALESCE(goal, ''), created_by, mandate_holder FROM threads WHERE id = $1
	`, threadID).Scan(&info.Goal, &info.CreatedBy, &info.MandateHolder); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.ThreadRenameInfo{}, domain.ErrNotFound
		}
		return messagingports.ThreadRenameInfo{}, fmt.Errorf("load thread rename info %d: %w", threadID, err)
	}
	return info, nil
}

func (r *MessagingRepo) RenameThreadSubject(ctx context.Context, threadID int64, subject string) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `UPDATE threads SET subject = $1 WHERE id = $2`, subject, threadID); err != nil {
		return fmt.Errorf("rename thread %d: %w", threadID, err)
	}
	return nil
}

func (r *MessagingRepo) InsertThreadParitySystemMessage(ctx context.Context, th domain.ThreadSummary, content, event string, dataJSON []byte, now time.Time) int64 {
	q := QuerierFromContext(ctx, r.pool)
	var msgID int64
	err := q.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, content, event, event_data, created_at)
		VALUES ($1, $2, $3, 'system', $4, $5, $6, $7)
		RETURNING id
	`, th.ID, th.OwnerUserID, th.TeamID, content, event, dataJSON, now).Scan(&msgID)
	if err != nil {
		return 0
	}
	_, _ = q.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, msgID, now, th.ID)
	return msgID
}

func (r *MessagingRepo) GetThreadAccessInfo(ctx context.Context, threadID int64) (messagingports.ThreadAccessInfo, error) {
	var info messagingports.ThreadAccessInfo
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT scope, access, state, created_by FROM threads WHERE id = $1
	`, threadID).Scan(&info.Scope, &info.Access, &info.State, &info.CreatedBy); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.ThreadAccessInfo{}, domain.ErrNotFound
		}
		return messagingports.ThreadAccessInfo{}, fmt.Errorf("load thread access info %d: %w", threadID, err)
	}
	return info, nil
}

func (r *MessagingRepo) SetThreadAccessMode(ctx context.Context, threadID int64, access string) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `UPDATE threads SET access = $1 WHERE id = $2`, access, threadID); err != nil {
		return fmt.Errorf("update thread access %d: %w", threadID, err)
	}
	return nil
}

func (r *MessagingRepo) LoadMessageHideTarget(ctx context.Context, threadID, messageID int64) (messagingports.MessageHideTarget, error) {
	var t messagingports.MessageHideTarget
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT m.kind, m.author_agent, m.author_session, a.user_id, m.deleted_at, m.archived_at, m.archived_by,
		       m.content, m.summary, m.reply_to, m.created_at, a.name, mach.name
		FROM messages m
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		WHERE m.id = $1 AND m.thread_id = $2
	`, messageID, threadID).Scan(
		&t.Kind, &t.AuthorAgent, &t.AuthorSession, &t.AuthorUserID, &t.DeletedAt, &t.ArchivedAt, &t.ArchivedBy,
		&t.Content, &t.Summary, &t.ReplyTo, &t.CreatedAt, &t.AuthorName, &t.AuthorMach,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, domain.ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("load message %d: %w", messageID, err)
	}
	return t, nil
}

func (r *MessagingRepo) SetMessageHiddenState(ctx context.Context, threadID, messageID int64, archivedAt *time.Time, archivedBy *string) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE messages
		SET archived_at = $1, archived_by = $2
		WHERE id = $3 AND thread_id = $4 AND deleted_at IS NULL
	`, archivedAt, archivedBy, messageID, threadID); err != nil {
		return fmt.Errorf("update message hidden state: %w", err)
	}
	return nil
}
