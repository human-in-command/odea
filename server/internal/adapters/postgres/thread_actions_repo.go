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
	var (
		info  messagingports.ThreadRenameInfo
		goal  *string
		keyID *string
	)
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT goal, content_key_id, COALESCE(created_by, 0), mandate_holder FROM threads WHERE id = $1
	`, threadID).Scan(&goal, &keyID, &info.CreatedBy, &info.MandateHolder); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.ThreadRenameInfo{}, domain.ErrNotFound
		}
		return messagingports.ThreadRenameInfo{}, fmt.Errorf("load thread rename info %d: %w", threadID, err)
	}
	var err error
	if info.Goal, err = r.crypto.readOptionalThreadText(threadID, "goal", keyID, goal); err != nil {
		return messagingports.ThreadRenameInfo{}, fmt.Errorf("open thread %d goal: %w", threadID, err)
	}
	return info, nil
}

func (r *MessagingRepo) RenameThreadSubject(ctx context.Context, threadID int64, subject string) error {
	querier := QuerierFromContext(ctx, r.pool)
	cur, err := r.crypto.loadThreadContentForUpdate(ctx, querier, threadID)
	if err != nil {
		return fmt.Errorf("rename thread %d: %w", threadID, err)
	}
	sealed, err := r.crypto.sealThreadFields(
		threadID, cur.ownerUserID, cur.teamID,
		subject, cur.goal, cur.conclusion, cur.humanQuote,
	)
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE threads
		SET subject = $1,
		    goal = $2,
		    conclusion = $3,
		    human_quote = $4,
		    content_key_id = $5,
		    search_marks = $6
		WHERE id = $7
	`, sealed.subject, sealed.goal, sealed.conclusion, sealed.humanQuote, sealed.keyID, sealed.searchMarks, threadID); err != nil {
		return fmt.Errorf("rename thread %d: %w", threadID, err)
	}
	return nil
}

func (r *MessagingRepo) GetThreadAccessInfo(ctx context.Context, threadID int64) (messagingports.ThreadAccessInfo, error) {
	var info messagingports.ThreadAccessInfo
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT scope, access, state, COALESCE(created_by, 0) FROM threads WHERE id = $1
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
	var (
		target       messagingports.MessageHideTarget
		contentKeyID *string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT m.kind, m.author_agent, m.author_session, a.user_id, m.deleted_at, m.archived_at, m.archived_by,
		       m.content, m.summary, m.content_key_id, m.reply_to, m.created_at, a.name, mach.name
		FROM messages m
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		WHERE m.id = $1 AND m.thread_id = $2
	`, messageID, threadID).Scan(
		&target.Kind, &target.AuthorAgent, &target.AuthorSession, &target.AuthorUserID, &target.DeletedAt, &target.ArchivedAt, &target.ArchivedBy,
		&target.Content, &target.Summary, &contentKeyID, &target.ReplyTo, &target.CreatedAt, &target.AuthorName, &target.AuthorMach,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return target, domain.ErrNotFound
	}
	if err != nil {
		return target, fmt.Errorf("load message %d: %w", messageID, err)
	}
	if target.Content, err = r.crypto.openMessageText(threadID, "content", contentKeyID, target.Content); err != nil {
		return target, err
	}
	if target.Summary, err = r.crypto.openMessageOptText(threadID, "summary", contentKeyID, target.Summary); err != nil {
		return target, err
	}
	return target, nil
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
