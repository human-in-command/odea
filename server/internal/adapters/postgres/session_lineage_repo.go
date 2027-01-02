package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const sessionRelayRankSQL = `(SELECT count(*) FROM sessions o WHERE o.lineage_id = s.lineage_id AND o.id <= s.id)`

func startSessionLineage(ctx context.Context, db Querier, sessionID int64) (int64, error) {
	var lineageID int64
	if err := db.QueryRow(ctx, `
		INSERT INTO session_lineages (current_session_id, code)
		SELECT s.id, CASE WHEN `+lineageCodeFreeSQL+` THEN s.code END
		FROM sessions s WHERE s.id = $1
		RETURNING id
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

func readLineageContinuation(ctx context.Context, db Querier, cause domain.LineageCause, lineageID, predID, succID int64, own *int64) (domain.LineageContinuation, error) {
	next := domain.LineageContinuation{Cause: cause, AlreadyShared: own != nil && *own == lineageID}
	if err := db.QueryRow(ctx, `
		SELECT current_session_id = $2,
		       EXISTS (SELECT 1 FROM handoffs h
		               WHERE h.session_id = $2 AND h.state = 'done'
		                 AND h.successor_session_id IS DISTINCT FROM $3
		                 AND h.successor_session_id IS NOT NULL),
		       EXISTS (SELECT 1 FROM sessions o WHERE o.lineage_id = $4 AND o.id <> $3)
		FROM session_lineages WHERE id = $1
		FOR NO KEY UPDATE
	`, lineageID, predID, succID, own).Scan(&next.PredecessorIsCurrent, &next.PredecessorHandedOver, &next.SuccessorHasOtherRelays); err != nil {
		return next, fmt.Errorf("read lineage %d: %w", lineageID, err)
	}
	return next, nil
}

func (r *OrchestrationRepo) ReadSuccession(ctx context.Context, predID, succID int64) (domain.Succession, error) {
	db := QuerierFromContext(ctx, r.pool)
	var next domain.Succession
	var own string
	if err := db.QueryRow(ctx, `
		SELECT `+sessionRelayRankSQL+`, COALESCE(l.code, s.code),
		       (SELECT successor.code FROM sessions successor WHERE successor.id = $2)
		FROM sessions s LEFT JOIN session_lineages l ON l.id = s.lineage_id
		WHERE s.id = $1
	`, predID, succID).Scan(&next.PredecessorRank, &next.Code, &own); err != nil {
		return domain.Succession{}, fmt.Errorf("read the succession of session %d: %w", predID, err)
	}
	joins, err := r.wouldJoinLineage(ctx, db, predID, succID)
	if err != nil {
		return domain.Succession{}, err
	}
	if !joins {
		next.Code = own
	}
	return next, nil
}

func (r *OrchestrationRepo) wouldJoinLineage(ctx context.Context, db Querier, predID, succID int64) (bool, error) {
	locked, err := lockSessionLineage(ctx, db, predID)
	if err != nil || locked == nil {
		return err == nil, err
	}
	own, err := lockSessionLineage(ctx, db, succID)
	if err != nil {
		return false, err
	}
	next, err := readLineageContinuation(ctx, db, domain.LineageCauseHandoff, *locked, predID, succID, own)
	if err != nil {
		return false, err
	}
	return domain.JoinsPredecessorLineage(next), nil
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
	next, err := readLineageContinuation(ctx, db, cause, shared, predID, succID, own)
	if err != nil {
		return err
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
			if err := moveStructureObservations(ctx, db, *own, shared); err != nil {
				return err
			}
			if err := moveLineageWakeups(ctx, db, *own, shared); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `DELETE FROM session_lineages WHERE id = $1`, *own); err != nil {
				return fmt.Errorf("remove lineage %d left by session %d: %w", *own, succID, err)
			}
		}
	}
	if _, err := db.Exec(ctx, `
		UPDATE session_lineages
		SET current_session_id = $2,
		    code = COALESCE(code, (SELECT s.code FROM sessions s WHERE s.id = $3 AND `+lineageCodeFreeSQL+`))
		WHERE id = $1
	`, shared, succID, predID); err != nil {
		return fmt.Errorf("set the current relay of lineage %d to %d: %w", shared, succID, err)
	}
	if _, err := db.Exec(ctx, `
		UPDATE sessions
		SET code = COALESCE((SELECT l.code FROM session_lineages l WHERE l.id = $2), (SELECT p.code FROM sessions p WHERE p.id = $3))
		WHERE id = $1
	`, succID, shared, predID); err != nil {
		return fmt.Errorf("give session %d the code of lineage %d: %w", succID, shared, err)
	}
	return nil
}

func moveLineageWakeups(ctx context.Context, db Querier, from, into int64) error {
	if _, err := db.Exec(ctx, `UPDATE wakeups SET target_lineage_id = $2 WHERE target_lineage_id = $1`, from, into); err != nil {
		return fmt.Errorf("move wakeups of lineage %d to lineage %d: %w", from, into, err)
	}
	return nil
}
