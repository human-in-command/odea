package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

var _ contentports.SecretApprovalRepository = (*ContentRepo)(nil)

const secretApprovalSelect = `
	SELECT ap.secret_id, sec.thread_id, ap.owner_user_id, sec.entrusted_by,
	       ap.sender_session_id, sender.ended_at IS NULL,
	       ap.recipient_session_id, recipient.ended_at IS NULL,
	       ap.state, sec.expires_at, sec.note, sec.content_key_id
	FROM secret_share_approvals ap
	JOIN secrets sec ON sec.id = ap.secret_id
	JOIN sessions sender ON sender.id = ap.sender_session_id
	JOIN sessions recipient ON recipient.id = ap.recipient_session_id
`

func scanSecretApproval(row pgx.Row) (domain.SecretShareApproval, *string, error) {
	var approval domain.SecretShareApproval
	var state string
	var noteKeyID *string
	if err := row.Scan(&approval.SecretID, &approval.ThreadID, &approval.OwnerUserID, &approval.SenderAgentID,
		&approval.SenderSessionID, &approval.SenderOpen, &approval.RecipientSessionID, &approval.RecipientOpen,
		&state, &approval.ExpiresAt, &approval.Note, &noteKeyID); err != nil {
		return domain.SecretShareApproval{}, nil, err
	}
	approval.State = domain.SecretShareApprovalState(state)
	return approval, noteKeyID, nil
}

func (r *ContentRepo) RecordSecretApproval(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope, approval domain.SecretShareApproval) (domain.SecretRecord, error) {
	rec.MessageID, rec.RecipientCount = 0, 1
	id, err := r.insertSecret(ctx, rec, env)
	if err != nil {
		return domain.SecretRecord{}, err
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO secret_share_approvals (secret_id, owner_user_id, sender_session_id, recipient_session_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, id, approval.OwnerUserID, approval.SenderSessionID, approval.RecipientSessionID, rec.EntrustedAt); err != nil {
		return domain.SecretRecord{}, fmt.Errorf("insert secret share approval: %w", err)
	}
	rec.ID = id
	return rec, nil
}

func (r *ContentRepo) LockSecretApproval(ctx context.Context, ownerUserID, secretID int64) (domain.SecretShareApproval, error) {
	approval, noteKeyID, err := scanSecretApproval(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		secretApprovalSelect+` WHERE ap.secret_id = $1 AND ap.owner_user_id = $2 FOR UPDATE OF ap`, secretID, ownerUserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SecretShareApproval{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.SecretShareApproval{}, fmt.Errorf("lock secret share approval %d: %w", secretID, err)
	}
	if approval.Note, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("secrets", "note", approval.ThreadID), noteKeyID, approval.Note); err != nil {
		return domain.SecretShareApproval{}, fmt.Errorf("open secret %d note: %w", secretID, err)
	}
	return approval, nil
}

func (r *ContentRepo) ReleaseSecret(ctx context.Context, approval domain.SecretShareApproval, messageID int64) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE secrets SET message_id = $2
		WHERE id = $1 AND message_id IS NULL AND erased_at IS NULL
	`, approval.SecretID, messageID)
	if err != nil {
		return fmt.Errorf("release secret %d: %w", approval.SecretID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("release secret %d: %w", approval.SecretID, domain.ErrNotFound)
	}
	return r.insertSecretRecipient(ctx, approval.SecretID, approval.RecipientSessionID)
}

func (r *ContentRepo) CloseSecretApproval(ctx context.Context, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error) {
	return closeSecretApproval(ctx, QuerierFromContext(ctx, r.pool), secretID, state, answeredBy, now)
}

func closeSecretApproval(ctx context.Context, querier Querier, secretID int64, state domain.SecretShareApprovalState, answeredBy *int64, now time.Time) (bool, error) {
	tag, err := querier.Exec(ctx, `
		UPDATE secret_share_approvals
		SET state = $2, answered_by = $3, closed_at = $4
		WHERE secret_id = $1 AND state = 'pending'
	`, secretID, string(state), answeredBy, now)
	if err != nil {
		return false, fmt.Errorf("close secret share approval %d: %w", secretID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *ContentRepo) NotifySecretSender(ctx context.Context, approval domain.SecretShareApproval, line string, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, approval.SenderAgentID, nil, line)
	if err != nil {
		return fmt.Errorf("seal secret sender notice: %w", err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO breadcrumbs (to_agent, kind, line, created_at, to_session, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, approval.SenderAgentID, domain.BreadcrumbKindSignal, storedLine, now, approval.SenderSessionID, keyID); err != nil {
		return fmt.Errorf("insert secret sender notice: %w", err)
	}
	return nil
}
