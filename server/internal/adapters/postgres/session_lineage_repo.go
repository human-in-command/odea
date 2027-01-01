package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const sessionRelayRankSQL = `(SELECT count(*) FROM sessions o WHERE o.lineage_id = s.lineage_id AND o.id <= s.id)`

func (r *OrchestrationRepo) SessionRelayRank(ctx context.Context, sessionID int64) (int, error) {
	var rank int
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT `+sessionRelayRankSQL+` FROM sessions s WHERE s.id = $1
	`, sessionID).Scan(&rank); err != nil {
		return 0, fmt.Errorf("read the relay rank of session %d: %w", sessionID, err)
	}
	return rank, nil
}

func startSessionLineage(ctx context.Context, db Querier, sessionID int64) (int64, error) {
	var lineageID int64
	if err := db.QueryRow(ctx, `
		INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id
	`, sessionID).Scan(&lineageID); err != nil {
		return 0, fmt.Errorf("create the lineage of session %d: %w", sessionID, err)
	}
	if _, err := db.Exec(ctx, `UPDATE sessions SET lineage_id = $2 WHERE id = $1`, sessionID, lineageID); err != nil {
		return 0, fmt.Errorf("set the lineage of session %d: %w", sessionID, err)
	}
	return lineageID, nil
}

func lockSessionLineage(ctx context.Context, db Querier, sessionID int64) (*int64, error) {
	var lineageID *int64
	if err := db.QueryRow(ctx, `
		SELECT lineage_id FROM sessions WHERE id = $1 FOR NO KEY UPDATE
	`, sessionID).Scan(&lineageID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = domain.ErrNotFound
		}
		return nil, fmt.Errorf("lock the lineage of session %d: %w", sessionID, err)
	}
	return lineageID, nil
}

func continueSessionLineage(ctx context.Context, db Querier, cause domain.LineageCause, predID, succID int64) error {
	locked, err := lockSessionLineage(ctx, db, predID)
	if err != nil {
		return err
	}
	var shared int64
	if locked != nil {
		shared = *locked
	} else if shared, err = startSessionLineage(ctx, db, predID); err != nil {
		return err
	}
	own, err := lockSessionLineage(ctx, db, succID)
	if err != nil {
		return err
	}
	next := domain.LineageContinuation{Cause: cause, AlreadyShared: own != nil && *own == shared}
	if err := db.QueryRow(ctx, `
		SELECT current_session_id = $2,
		       EXISTS (SELECT 1 FROM handoffs h
		               WHERE h.session_id = $2 AND h.state = 'done'
		                 AND h.successor_session_id IS DISTINCT FROM $3
		                 AND h.successor_session_id IS NOT NULL),
		       EXISTS (SELECT 1 FROM sessions o WHERE o.lineage_id = $4 AND o.id <> $3)
		FROM session_lineages WHERE id = $1
		FOR NO KEY UPDATE
	`, shared, predID, succID, own).Scan(&next.PredecessorIsCurrent, &next.PredecessorHandedOver, &next.SuccessorHasOtherRelays); err != nil {
		return fmt.Errorf("read lineage %d: %w", shared, err)
	}
	if !domain.JoinsPredecessorLineage(next) {
		if own == nil {
			_, err = startSessionLineage(ctx, db, succID)
		}
		return err
	}
	if !next.AlreadyShared {
		if _, err := db.Exec(ctx, `UPDATE sessions SET lineage_id = $2 WHERE id = $1`, succID, shared); err != nil {
			return fmt.Errorf("move session %d into lineage %d: %w", succID, shared, err)
		}
		if own != nil {
			if err := mergeSeatHolds(ctx, db, *own, shared); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `DELETE FROM session_lineages WHERE id = $1`, *own); err != nil {
				return fmt.Errorf("remove lineage %d left by session %d: %w", *own, succID, err)
			}
		}
	}
	if _, err := db.Exec(ctx, `
		UPDATE session_lineages SET current_session_id = $2 WHERE id = $1
	`, shared, succID); err != nil {
		return fmt.Errorf("set the current relay of lineage %d to %d: %w", shared, succID, err)
	}
	return nil
}
