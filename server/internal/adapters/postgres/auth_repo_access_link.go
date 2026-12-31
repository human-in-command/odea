package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

var (
	_ authports.AccessLinks     = (*AuthRepo)(nil)
	_ authports.AccessLinkAudit = (*AuthRepo)(nil)
)

const accessLinkListLimit = 200

const accessLinkColumns = `id, user_id, created_by_user_id, created_at, expires_at, used_at, revoked_at, revoked_by_user_id`

func scanAccessLink(row pgx.Row) (domain.AccessLink, error) {
	var link domain.AccessLink
	err := row.Scan(&link.ID, &link.UserID, &link.CreatedByUserID, &link.CreatedAt, &link.ExpiresAt,
		&link.UsedAt, &link.RevokedAt, &link.RevokedByUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AccessLink{}, domain.ErrNotFound
	}
	return link, err
}

func (r *AuthRepo) AccessLinkByID(ctx context.Context, linkID int64) (domain.AccessLink, error) {
	link, err := scanAccessLink(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		`SELECT `+accessLinkColumns+` FROM access_links WHERE id = $1`, linkID))
	if err != nil {
		return domain.AccessLink{}, fmt.Errorf("get access link %d: %w", linkID, err)
	}
	return link, nil
}

func (r *AuthRepo) AccessLinkByHash(ctx context.Context, tokenHash string) (domain.AccessLink, error) {
	link, err := scanAccessLink(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		`SELECT `+accessLinkColumns+` FROM access_links WHERE token_hash = $1`, tokenHash))
	if err != nil {
		return domain.AccessLink{}, fmt.Errorf("get access link: %w", err)
	}
	return link, nil
}

func (r *AuthRepo) OpenAccessLink(ctx context.Context, userID int64) (*domain.AccessLink, error) {
	link, err := scanAccessLink(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		`SELECT `+accessLinkColumns+` FROM access_links
		 WHERE user_id = $1 AND used_at IS NULL AND revoked_at IS NULL`, userID))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get open access link user=%d: %w", userID, err)
	}
	return &link, nil
}

func (r *AuthRepo) ListAccessLinks(ctx context.Context) ([]domain.AccessLink, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx,
		`SELECT `+accessLinkColumns+` FROM access_links ORDER BY created_at DESC, id DESC LIMIT $1`,
		accessLinkListLimit)
	if err != nil {
		return nil, fmt.Errorf("list access links: %w", err)
	}
	defer rows.Close()
	links := make([]domain.AccessLink, 0)
	for rows.Next() {
		link, err := scanAccessLink(rows)
		if err != nil {
			return nil, fmt.Errorf("scan access link: %w", err)
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate access links: %w", err)
	}
	return links, nil
}

func (r *AuthRepo) InsertAccessLink(ctx context.Context, link domain.AccessLink, tokenHash string) (int64, error) {
	var linkID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO access_links (token_hash, user_id, created_by_user_id, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id
	`, tokenHash, link.UserID, link.CreatedByUserID, link.CreatedAt, link.ExpiresAt).Scan(&linkID)
	if err != nil {
		return 0, fmt.Errorf("insert access link user=%d: %w", link.UserID, err)
	}
	return linkID, nil
}

func (r *AuthRepo) SaveAccessLinkEnd(ctx context.Context, link domain.AccessLink) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE access_links SET used_at = $2, revoked_at = $3, revoked_by_user_id = $4
		WHERE id = $1
	`, link.ID, link.UsedAt, link.RevokedAt, link.RevokedByUserID); err != nil {
		return fmt.Errorf("close access link %d: %w", link.ID, err)
	}
	return nil
}

type accessLinkDetails struct {
	LinkID int64 `json:"link_id"`
}

var accessLinkLoginMethods = map[domain.AuditAction]domain.LoginMethod{
	domain.AuditActionAccessLinkCreate: domain.LoginMethodAccessLinkCreated,
	domain.AuditActionAccessLinkUse:    domain.LoginMethodAccessLink,
}

func (r *AuthRepo) RecordAccessLinkEvent(ctx context.Context, event authports.AccessLinkEvent) error {
	details, err := json.Marshal(accessLinkDetails{LinkID: event.Link.ID})
	if err != nil {
		return fmt.Errorf("marshal access link details: %w", err)
	}
	querier := QuerierFromContext(ctx, r.pool)
	actorKind, actorUserID := domain.AuditActorKind(domain.AuditActorUser), &event.ActorUserID
	if event.ActorUserID == 0 {
		actorKind, actorUserID = domain.AuditActorSystem, nil
	}
	creatorUserID := &event.Link.CreatedByUserID
	if event.Link.FromServer() {
		creatorUserID = nil
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		VALUES ($1, $2, $3, $4, 'user', $5, $6)
	`, event.At, actorKind, actorUserID, string(event.Action), event.Link.UserID, details); err != nil {
		return fmt.Errorf("audit %s user=%d: %w", event.Action, event.Link.UserID, err)
	}
	method, logged := accessLinkLoginMethods[event.Action]
	if !logged {
		return nil
	}
	ip := event.IP
	if ip == "" && method.IsSignIn() {
		ip = "127.0.0.1"
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO ui_logins (ok, user_id, ip, origin, browser, method, actor_user_id)
		VALUES (TRUE, $1, $2, $3, $4, $5, $6)
	`, event.Link.UserID, domain.TruncateRunes(ip, 64), event.Origin, domain.TruncateRunes(event.Browser, 200),
		string(method), creatorUserID); err != nil {
		return fmt.Errorf("log %s user=%d: %w", method, event.Link.UserID, err)
	}
	return nil
}
