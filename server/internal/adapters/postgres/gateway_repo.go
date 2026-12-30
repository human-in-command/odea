package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

// GatewayRepo implements authports.GatewayLookup backed by PostgreSQL.
type GatewayRepo struct {
	pool *pgxpool.Pool
}

var _ authports.GatewayLookup = (*GatewayRepo)(nil)

const gatewayIssuerSuspendedSQL = `EXISTS (
	SELECT 1 FROM users issuer
	WHERE issuer.state <> 'active' AND issuer.id = COALESCE(g.created_by_user_id, (
		SELECT m.owner_user_id FROM agents a JOIN machines m ON m.id = a.machine_id WHERE a.id = g.agent_id
	))
)`

// NewGatewayRepo creates a GatewayRepo bound to pool.
func NewGatewayRepo(pool *pgxpool.Pool) *GatewayRepo {
	return &GatewayRepo{pool: pool}
}

func (r *GatewayRepo) GetGatewayByTokenHash(ctx context.Context, tokenHash string) (domain.Gateway, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.Gateway
	err := q.QueryRow(ctx, `
		SELECT g.id, g.thread_id, g.name, g.agent_id, g.token_hash, g.permissions, g.expires_at, g.revoked_at,
			`+gatewayIssuerSuspendedSQL+`
		FROM gateways g
		WHERE g.token_hash = $1
	`, tokenHash).Scan(
		&out.ID, &out.ThreadID, &out.Name, &out.AgentID,
		&out.TokenHash, &out.Permissions, &out.ExpiresAt, &out.RevokedAt,
		&out.IssuerSuspended,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Gateway{}, domain.ErrNotFound
		}
		return domain.Gateway{}, fmt.Errorf("get gateway by token hash: %w", err)
	}
	return out, nil
}
