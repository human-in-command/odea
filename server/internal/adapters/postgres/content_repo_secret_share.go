package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
)

func (r *ContentRepo) GetSecretShareParty(ctx context.Context, threadID, sessionID int64) (domain.SecretShareParty, error) {
	querier := QuerierFromContext(ctx, r.pool)
	party := domain.SecretShareParty{SessionID: sessionID}
	err := querier.QueryRow(ctx, `
		SELECT COALESCE(a.user_id, m.owner_user_id, 0),
		       s.ended_at IS NULL,
		       EXISTS (
		           SELECT 1 FROM thread_participants tp
		           WHERE tp.thread_id = $1 AND tp.agent_id = s.agent_id
		             AND (tp.session_id IS NULL OR tp.session_id = s.id)
		       ),
		       EXISTS (
		           SELECT 1 FROM availabilities av
		           WHERE av.liaison_session_id = s.id AND av.revoked_at IS NULL
		             AND (av.expires_at IS NULL OR av.expires_at > now())
		       )
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $2 AND a.agent_type <> 'human'
	`, threadID, sessionID).Scan(&party.OwnerUserID, &party.Open, &party.InThread, &party.ActsForTeam)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.SecretShareParty{}, fmt.Errorf("get secret share party %d in thread %d: %w", sessionID, threadID, err)
	}
	return party, nil
}
