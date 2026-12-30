package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (r *AuthRepo) ListBrowserSessions(ctx context.Context, userID int64, currentTokenHash string, now time.Time) ([]domain.BrowserSession, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, browser, ip, created_at, last_used_on, token_hash = $2 AS current
		FROM ui_sessions
		WHERE user_id = $1 AND expires_at > $3
		ORDER BY current DESC, last_used_on DESC NULLS LAST, id DESC
	`, userID, currentTokenHash, now)
	if err != nil {
		return nil, fmt.Errorf("list browser sessions user=%d: %w", userID, err)
	}
	defer rows.Close()
	var out []domain.BrowserSession
	for rows.Next() {
		var item domain.BrowserSession
		if err := rows.Scan(&item.ID, &item.Browser, &item.IP, &item.CreatedAt, &item.LastUsedOn, &item.Current); err != nil {
			return nil, fmt.Errorf("scan browser session user=%d: %w", userID, err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate browser sessions user=%d: %w", userID, err)
	}
	return out, nil
}

func (r *AuthRepo) DeleteOtherBrowserSession(ctx context.Context, userID, browserID int64, currentTokenHash string) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`DELETE FROM ui_sessions WHERE user_id = $1 AND id = $2 AND token_hash <> $3`,
		userID, browserID, currentTokenHash)
	if err != nil {
		return false, fmt.Errorf("delete browser session user=%d: %w", userID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *AuthRepo) DeleteOtherBrowserSessions(ctx context.Context, userID int64, currentTokenHash string) (int64, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`DELETE FROM ui_sessions WHERE user_id = $1 AND token_hash <> $2`, userID, currentTokenHash)
	if err != nil {
		return 0, fmt.Errorf("delete other browser sessions user=%d: %w", userID, err)
	}
	return tag.RowsAffected(), nil
}

func (r *AuthRepo) RecordBrowserSessionUse(ctx context.Context, tokenHash string, day time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`UPDATE ui_sessions SET last_used_on = $2 WHERE token_hash = $1 AND (last_used_on IS NULL OR last_used_on < $2)`,
		tokenHash, day); err != nil {
		return fmt.Errorf("record browser session use: %w", err)
	}
	return nil
}
