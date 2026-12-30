package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIAccountRepository = (*UIRepo)(nil)

func (r *UIRepo) GetUIDocument(ctx context.Context, docID, viewerUserID int64) (uiports.UIDocumentDetailRow, error) {
	var (
		row         uiports.UIDocumentDetailRow
		threadKeyID *string
		docContent  string
		docKeyID    *string
		fbContent   *string
		fbThreadID  *int64
		fbKeyID     *string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT d.id, d.thread_id, t.subject, t.content_key_id, d.deck_id, d.title, d.content, d.content_key_id,
		       fb.content, fb.thread_id, fb.content_key_id,
		       COALESCE(a.name || '@' || m.name, ''), a.name, m.name, a.agent_type,
		       COALESCE(a.user_id, m.owner_user_id, 0),
		       d.created_at, d.archived_at, d.archived_by,
		       dk.audience, dt.pinned_at, dt.pinned_by,
		       COALESCE(fb.version, 1)
		FROM documents d
		JOIN threads t ON t.id = d.thread_id
		LEFT JOIN decks dk ON dk.id = d.deck_id
		LEFT JOIN deck_threads dt ON dt.deck_id = d.deck_id AND dt.thread_id = d.thread_id
		LEFT JOIN LATERAL (
			SELECT b.content, b.thread_id, b.content_key_id, b.version
			FROM blocks b
			WHERE b.deck_id = d.deck_id
			ORDER BY b.position ASC
			LIMIT 1
		) fb ON d.deck_id IS NOT NULL
		JOIN agents a ON a.id = d.created_by
		JOIN machines m ON m.id = a.machine_id
		WHERE d.id = $1
		  AND `+strings.ReplaceAll(uiUserSeesThreadSQL, "$1", "$2")+`
	`, docID, viewerUserID).Scan(
		&row.ID, &row.ThreadID, &row.ThreadSubject, &threadKeyID, &row.DeckID, &row.Title, &docContent, &docKeyID,
		&fbContent, &fbThreadID, &fbKeyID,
		&row.Handle, &row.AgentName, &row.MachineName, &row.AgentType,
		&row.OwnerUserID,
		&row.CreatedAt, &row.ArchivedAt, &row.ArchivedBy,
		&row.Audience, &row.PinnedAt, &row.PinnedBy, &row.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIDocumentDetailRow{}, domain.ErrNotFound
		}
		return uiports.UIDocumentDetailRow{}, fmt.Errorf("get ui document %d: %w", docID, err)
	}
	if row.ThreadSubject, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.ThreadSubject); err != nil {
		return uiports.UIDocumentDetailRow{}, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
	}
	if row.Title, err = r.crypto.openText("documents", "title", row.ThreadID, docKeyID, row.Title); err != nil {
		return uiports.UIDocumentDetailRow{}, fmt.Errorf("decrypt ui document %d title: %w", docID, err)
	}
	if fbContent != nil && fbThreadID != nil {
		if row.Content, err = r.crypto.openText("blocks", "content", *fbThreadID, fbKeyID, *fbContent); err != nil {
			return uiports.UIDocumentDetailRow{}, fmt.Errorf("decrypt ui document %d block content: %w", docID, err)
		}
	} else if row.Content, err = r.crypto.openText("documents", "content", row.ThreadID, docKeyID, docContent); err != nil {
		return uiports.UIDocumentDetailRow{}, fmt.Errorf("decrypt ui document %d content: %w", docID, err)
	}
	return row, nil
}

func (r *UIRepo) ListAuthFactors(ctx context.Context, userID int64) ([]uiports.UIAuthFactorRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
			SELECT id, kind, label, data, created_at, last_used_at
			FROM auth_factors
			WHERE user_id = $1
			ORDER BY (kind = 'code') DESC, created_at ASC, id ASC
		`, userID)
	if err != nil {
		return nil, fmt.Errorf("list auth factors: %w", err)
	}
	defer rows.Close()
	items := make([]uiports.UIAuthFactorRow, 0)
	for rows.Next() {
		var row uiports.UIAuthFactorRow
		if err := rows.Scan(&row.ID, &row.Kind, &row.Label, &row.RawData, &row.CreatedAt, &row.LastUsedAt); err != nil {
			return nil, fmt.Errorf("scan auth factor: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auth factors: %w", err)
	}
	return items, nil
}

func (r *UIRepo) ListAdminEnrollments(ctx context.Context, ownerUserID int64, stateFilter string, limit int, now time.Time) ([]domain.Enrollment, error) {
	items := make([]domain.Enrollment, 0)
	rows, err := r.q(ctx).Query(ctx, `
			SELECT id, owner_user_id, user_code, machine_name, COALESCE(account, ''),
			       kind, state, requested_at, expires_at, COALESCE(requested_ip, ''),
			       polls_count, decided_at, COALESCE(decided_by, ''), COALESCE(decision_note, '')
			FROM enrollments
			WHERE owner_user_id = $4 AND ($1 = 'all' OR state = $1) AND expires_at > $3
			ORDER BY requested_at DESC, id DESC
			LIMIT $2
		`, stateFilter, limit, now, ownerUserID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var e domain.Enrollment
			if rows.Scan(
				&e.ID, &e.OwnerUserID, &e.UserCode, &e.MachineName, &e.Account,
				&e.Kind, &e.State, &e.RequestedAt, &e.ExpiresAt, &e.RequestedIP,
				&e.PollsCount, &e.DecidedAt, &e.DecidedBy, &e.DecisionNote,
			) == nil {
				items = append(items, e)
			}
		}
	}
	return items, nil
}

func (r *UIRepo) ListUILogins(ctx context.Context, all bool, userID int64, limit int) ([]uiports.UILoginRow, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if all {
		rows, err = r.q(ctx).Query(ctx, `
			SELECT l.id, l.at, l.ok, COALESCE(u.login, ''), COALESCE(u.display_name, ''), l.ip, l.origin, l.browser, l.new_ip, l.method, l.seen_at, COALESCE(a.login, '')
			FROM ui_logins l
			LEFT JOIN users u ON u.id = l.user_id
			LEFT JOIN users a ON a.id = l.actor_user_id
			ORDER BY l.at DESC, l.id DESC
			LIMIT $1
		`, limit)
	} else {
		rows, err = r.q(ctx).Query(ctx, `
			SELECT l.id, l.at, l.ok, COALESCE(u.login, ''), COALESCE(u.display_name, ''), l.ip, l.origin, l.browser, l.new_ip, l.method, l.seen_at, COALESCE(a.login, '')
			FROM ui_logins l
			LEFT JOIN users u ON u.id = l.user_id
			LEFT JOIN users a ON a.id = l.actor_user_id
			WHERE l.user_id = $1
			ORDER BY l.at DESC, l.id DESC
			LIMIT $2
		`, userID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list ui logins: %w", err)
	}
	defer rows.Close()
	items := make([]uiports.UILoginRow, 0)
	for rows.Next() {
		var row uiports.UILoginRow
		if err := rows.Scan(&row.ID, &row.At, &row.OK, &row.Login, &row.DisplayName, &row.IP, &row.Origin, &row.Browser, &row.NewIP, &row.Method, &row.SeenAt, &row.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan ui login: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ui logins: %w", err)
	}
	return items, nil
}

func (r *UIRepo) MarkUILoginSeen(ctx context.Context, loginID, userID int64, now time.Time) (bool, error) {
	tag, err := r.q(ctx).Exec(ctx, `
		UPDATE ui_logins SET seen_at = $1
		WHERE id = $2 AND user_id = $3
	`, now, loginID, userID)
	if err != nil {
		return false, fmt.Errorf("mark login seen %d: %w", loginID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *UIRepo) ListUIMachineChoices(ctx context.Context, ownerUserID int64) ([]uiports.UIMachineChoiceRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT ic.id, m.name, ic.kind, ic.key, ic.state, ic.decided_at, ic.decided_by
		FROM inventory_choices ic
		JOIN machines m ON m.id = ic.machine_id
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		  AND ic.state IN ('confirmed', 'excluded')
		ORDER BY m.name ASC, ic.kind ASC, ic.key ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list machine choices: %w", err)
	}
	defer rows.Close()
	items := make([]uiports.UIMachineChoiceRow, 0)
	for rows.Next() {
		var (
			row         uiports.UIMachineChoiceRow
			kind, state string
		)
		if err := rows.Scan(&row.ID, &row.MachineName, &kind, &row.Key, &state, &row.DecidedAt, &row.DecidedBy); err != nil {
			return nil, fmt.Errorf("scan machine choice: %w", err)
		}
		row.Kind = domain.ChoiceKind(kind)
		row.State = domain.ChoiceState(state)
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machine choices: %w", err)
	}
	return items, nil
}
