package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	ports "odea/server/internal/ports/session"
)

var _ ports.SessionSecrets = (*SessionSecretRepo)(nil)

// SessionSecretRepo stores the hash of a session's secret. The hash is written
// at most once: an existing hash is never replaced or erased. Only the hash
// reaches this layer, never the secret.
type SessionSecretRepo struct {
	pool *pgxpool.Pool
}

// NewSessionSecretRepo returns a SessionSecretRepo backed by pool.
func NewSessionSecretRepo(pool *pgxpool.Pool) *SessionSecretRepo {
	return &SessionSecretRepo{pool: pool}
}

// SetSecretHashIfEmpty implements session.SessionSecrets.
func (r *SessionSecretRepo) SetSecretHashIfEmpty(ctx context.Context, sessionID int64, hash domain.SessionSecretHash) (bool, error) {
	if hash == "" {
		return false, fmt.Errorf("set session secret hash: %w", domain.ErrInvalidInput)
	}
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE sessions SET secret_hash = $2
		 WHERE id = $1 AND secret_hash IS NULL
	`, sessionID, string(hash))
	if err != nil {
		return false, fmt.Errorf("set secret hash of session %d: %w", sessionID, err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sessions WHERE id = $1)`, sessionID).Scan(&exists); err != nil {
		return false, fmt.Errorf("read session %d for its secret hash: %w", sessionID, err)
	}
	if !exists {
		return false, fmt.Errorf("set secret hash of session %d: %w", sessionID, domain.ErrNotFound)
	}
	return false, nil
}
