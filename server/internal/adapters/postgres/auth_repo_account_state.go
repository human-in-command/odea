package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

var _ authports.AccountStates = (*AuthRepo)(nil)

type accountStateDetails struct {
	Login string `json:"login"`
}

func (r *AuthRepo) LockAccountStandings(ctx context.Context, targetUserID int64) ([]domain.AccountStanding, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT id, login, platform_admin, state,
		       NOT EXISTS (SELECT 1 FROM auth_factors f WHERE f.user_id = users.id AND f.kind = 'code'),
		       kind
		FROM users
		WHERE platform_admin OR id = $1
		ORDER BY id
		FOR UPDATE
	`, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("lock account standings: %w", err)
	}
	defer rows.Close()
	accounts := make([]domain.AccountStanding, 0)
	for rows.Next() {
		var account domain.AccountStanding
		if err := rows.Scan(&account.UserID, &account.Login, &account.PlatformAdmin, &account.State, &account.AwaitsFirstCode, &account.Kind); err != nil {
			return nil, fmt.Errorf("scan account standing: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account standings: %w", err)
	}
	return accounts, nil
}

func (r *AuthRepo) SetAccountState(ctx context.Context, userID int64, state domain.OrgAccountState) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`UPDATE users SET state = $2 WHERE id = $1`, userID, string(state)); err != nil {
		return fmt.Errorf("update state of user=%d: %w", userID, err)
	}
	return nil
}

func (r *AuthRepo) WithdrawAdministratorRight(ctx context.Context, userID int64) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`UPDATE users SET platform_admin = FALSE WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("withdraw administrator right user=%d: %w", userID, err)
	}
	return nil
}

func (r *AuthRepo) DeleteAllUISessions(ctx context.Context, userID int64) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx,
		`DELETE FROM ui_sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete ui sessions user=%d: %w", userID, err)
	}
	return nil
}

func (r *AuthRepo) RecordAccountStateChange(ctx context.Context, actorUserID int64, account domain.AccountStanding, now time.Time) error {
	details, err := json.Marshal(accountStateDetails{Login: account.Login})
	if err != nil {
		return fmt.Errorf("marshal account state details: %w", err)
	}
	action := domain.AuditActionUserEnable
	if account.State == domain.OrgAccountStateSuspended {
		action = domain.AuditActionUserDisable
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		VALUES ($1, 'user', $2, $3, 'user', $4, $5)
	`, now, actorUserID, string(action), account.UserID, details); err != nil {
		return fmt.Errorf("audit %s user=%d: %w", action, account.UserID, err)
	}
	return nil
}
