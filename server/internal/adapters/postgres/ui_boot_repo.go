package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIBootRepository = (*UIRepo)(nil)

// HasPasskeyFactors reports whether at least one passkey auth factor is registered.
func (r *UIRepo) HasPasskeyFactors(ctx context.Context) (bool, error) {
	var count int64
	if err := r.q(ctx).QueryRow(ctx, `SELECT COUNT(*) FROM auth_factors WHERE kind = 'passkey'`).Scan(&count); err != nil {
		return false, fmt.Errorf("count passkey factors: %w", err)
	}
	return count > 0, nil
}

// GetAgentDisplay returns the stored message display preference for agentID.
func (r *UIRepo) GetAgentDisplay(ctx context.Context, agentID int64) (*string, error) {
	var raw *string
	err := r.q(ctx).QueryRow(ctx, `SELECT display FROM agents WHERE id = $1`, agentID).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("read display preference: %w", err)
	}
	return raw, nil
}

// GetUserDisplay returns the stored message display preference for userID.
func (r *UIRepo) GetUserDisplay(ctx context.Context, userID int64) (*string, error) {
	var raw *string
	err := r.q(ctx).QueryRow(ctx, `SELECT display FROM users WHERE id = $1`, userID).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("read display preference: %w", err)
	}
	return raw, nil
}

// SetAgentDisplay updates the message display preference for agentID.
func (r *UIRepo) SetAgentDisplay(ctx context.Context, agentID int64, display domain.MessageDisplay) error {
	if _, err := r.q(ctx).Exec(ctx, `UPDATE agents SET display = $1 WHERE id = $2`, string(display), agentID); err != nil {
		return fmt.Errorf("persist display preference: %w", err)
	}
	return nil
}

// SetUserDisplay updates the message display preference for userID.
func (r *UIRepo) SetUserDisplay(ctx context.Context, userID int64, display domain.MessageDisplay) error {
	if _, err := r.q(ctx).Exec(ctx, `UPDATE users SET display = $1 WHERE id = $2`, string(display), userID); err != nil {
		return fmt.Errorf("persist display preference: %w", err)
	}
	return nil
}
