package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func sayHandoffCancelled(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, sessionID, handoffID int64, now time.Time) error {
	var predecessor string
	if err := QuerierFromContext(ctx, pool).QueryRow(ctx, `
		SELECT a.name || '@' || m.name || '#' || COALESCE(NULLIF(trim(s.role), ''), s.code)
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1
	`, sessionID).Scan(&predecessor); err != nil {
		return fmt.Errorf("name the session of cancelled handoff %d: %w", handoffID, err)
	}
	detail := domain.HandoffDetail{
		HandoffID: handoffID, PredecessorSessionID: sessionID, Predecessor: predecessor, Stage: domain.HandoffLineStageSuccessorCancelled,
	}
	_, raw, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &detail})
	if err != nil {
		return err
	}
	_, err = (&OrchestrationRepo{pool: pool, crypto: crypto}).PostHandoffStageLines(ctx, sessionID, domain.HandoffSuccessorCancelledContent(predecessor), raw, now)
	return err
}
