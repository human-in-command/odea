package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func silentlyCancelPendingHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
) (int64, error) {
	return silentlyCancelHandoffNotesTx(ctx, pool, crypto, sessionID, cause, reason, now, false, false)
}

func silentlyCancelUndepositedHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
) (int64, error) {
	return silentlyCancelHandoffNotesTx(ctx, pool, crypto, sessionID, cause, reason, now, true, false)
}

func abandonDepositedHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
) (int64, error) {
	return silentlyCancelHandoffNotesTx(ctx, pool, crypto, sessionID, cause, reason, now, false, true)
}

func normalizeCancelReason(reason, fallback string) string {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		trimmed = fallback
	}
	return domain.TruncateRunes(trimmed, 500)
}

func handoffNoteCancelWhere(keepDeposited, onlyDeposited bool) string {
	whereSQL := `h.session_id = $1 AND h.state = 'handoff_note' AND h.successor_session_id IS NULL`
	if keepDeposited {
		return whereSQL + ` AND h.deposited_at IS NULL`
	}
	if onlyDeposited {
		return whereSQL + ` AND h.deposited_at IS NOT NULL`
	}
	return whereSQL
}

func sealHandoffAbandonFields(crypto contentCrypto, row lockedHandoffRow, reason string) (sealedHandoffFields, error) {
	nextReason := row.reason
	if nextReason == nil {
		rCopy := reason
		nextReason = &rCopy
	}
	return crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, nextReason, row.parameters)
}

func reportCancelledHandoffNoteTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID, handoffID int64,
	isDeposited bool,
	cause domain.HandoffAbandonCause,
	now time.Time,
) error {
	if !isDeposited || cause != domain.HandoffAbandonSessionEnded {
		return nil
	}
	return sayHandoffCancelled(ctx, pool, crypto, sessionID, handoffID, now)
}

func silentlyCancelHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
	keepDeposited bool,
	onlyDeposited bool,
) (int64, error) {
	trimmed := normalizeCancelReason(reason, "session ended")
	whereSQL := handoffNoteCancelWhere(keepDeposited, onlyDeposited)
	var affected int64
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		var txErr error
		affected, txErr = silentlyCancelHandoffNotesInTx(txCtx, pool, crypto, sessionID, whereSQL, cause, trimmed, now)
		return txErr
	})
	return affected, err
}

func silentlyCancelHandoffNotesInTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	sessionID int64,
	whereSQL string,
	cause domain.HandoffAbandonCause,
	reason string,
	now time.Time,
) (int64, error) {
	querier := QuerierFromContext(ctx, pool)
	locked, err := crypto.lockHandoffsForUpdate(ctx, querier, whereSQL, sessionID)
	if err != nil {
		return 0, err
	}
	var affected int64
	for _, row := range locked {
		sealed, err := sealHandoffAbandonFields(crypto, row, reason)
		if err != nil {
			return affected, err
		}
		var isDeposited bool
		if err := querier.QueryRow(ctx, `
			UPDATE handoffs
			SET state = 'abandoned',
			    due_at = NULL,
			    abandoned_at = COALESCE(abandoned_at, $2),
			    seen_at = COALESCE(seen_at, $2),
			    wait_cause = NULL,
			    waiting_since = NULL,
			    handoff_note = $3,
			    reason = $4,
			    parameters = $5,
			    content_key_id = $6,
			    abandon_cause = COALESCE(abandon_cause, $7)
			WHERE id = $1
			RETURNING deposited_at IS NOT NULL
		`, row.id, now, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, string(cause)).Scan(&isDeposited); err != nil {
			return affected, err
		}
		if err := reportCancelledHandoffNoteTx(ctx, pool, crypto, sessionID, row.id, isDeposited, cause, now); err != nil {
			return affected, err
		}
		affected++
	}
	if affected > 0 {
		if err := freeEndedSeats(ctx, &CrewRepo{pool: pool, crypto: crypto}, now, sessionID); err != nil {
			return affected, err
		}
		if err := cleanupEndedSessionAfterHandoffEndTx(ctx, pool, crypto, sessionID, now); err != nil {
			return affected, err
		}
	}
	return affected, nil
}

func listMachinePendingHandoffSessions(ctx context.Context, querier Querier, machineID int64) ([]int64, error) {
	var sessionIDs []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var sessionID int64
		if err := rows.Scan(&sessionID); err != nil {
			return err
		}
		sessionIDs = append(sessionIDs, sessionID)
		return nil
	}, `
		SELECT DISTINCT h.session_id
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		JOIN agents a ON a.id = s.agent_id
		WHERE a.machine_id = $1
		  AND h.state = 'handoff_note'
		  AND h.successor_session_id IS NULL
		ORDER BY h.session_id
	`, machineID); err != nil {
		return nil, fmt.Errorf("list pending handoff notes of machine %d: %w", machineID, err)
	}
	return sessionIDs, nil
}

func cancelMachineHandoffNotesTx(
	ctx context.Context,
	pool *pgxpool.Pool,
	crypto contentCrypto,
	machineID int64,
	reason string,
	now time.Time,
) ([]int64, error) {
	querier := QuerierFromContext(ctx, pool)
	sessionIDs, err := listMachinePendingHandoffSessions(ctx, querier, machineID)
	if err != nil {
		return nil, err
	}
	trimmed := normalizeCancelReason(reason, "machine sessions ended")
	for _, sessionID := range sessionIDs {
		locked, err := crypto.lockHandoffsForUpdate(ctx, querier,
			`h.session_id = $1 AND h.state = 'handoff_note' AND h.successor_session_id IS NULL`, sessionID)
		if err != nil {
			return nil, err
		}
		for _, row := range locked {
			sealed, err := sealHandoffAbandonFields(crypto, row, trimmed)
			if err != nil {
				return nil, err
			}
			var isDeposited bool
			if err := querier.QueryRow(ctx, `
				UPDATE handoffs
				SET state = 'abandoned',
				    due_at = NULL,
				    abandoned_at = COALESCE(abandoned_at, $2),
				    seen_at = COALESCE(seen_at, $2),
				    wait_cause = NULL,
				    waiting_since = NULL,
				    handoff_note = $3,
				    reason = $4,
				    parameters = $5,
				    content_key_id = $6,
				    abandon_cause = COALESCE(abandon_cause, $7)
				WHERE id = $1
				RETURNING deposited_at IS NOT NULL
			`, row.id, now, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, string(domain.HandoffAbandonSessionEnded)).Scan(&isDeposited); err != nil {
				return nil, err
			}
			if err := reportCancelledHandoffNoteTx(ctx, pool, crypto, sessionID, row.id, isDeposited, domain.HandoffAbandonSessionEnded, now); err != nil {
				return nil, err
			}
		}
	}
	if len(sessionIDs) > 0 {
		if err := freeEndedSeats(ctx, &CrewRepo{pool: pool, crypto: crypto}, now, sessionIDs...); err != nil {
			return nil, err
		}
	}
	return sessionIDs, nil
}

func cleanupEndedSessionAfterHandoffEndTx(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, sessionID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, pool)
	var endedAt *time.Time
	var endReason string
	err := querier.QueryRow(ctx, `
		SELECT ended_at, COALESCE(end_reason, '')
		FROM sessions
		WHERE id = $1
	`, sessionID).Scan(&endedAt, &endReason)
	if errors.Is(err, pgx.ErrNoRows) || endedAt == nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check ended session %d after handoff end: %w", sessionID, err)
	}
	return (&SessionRepo{pool: pool, crypto: crypto}).cleanupEndedSessionThreads(ctx, sessionID, apiv3.SessionEndReason(endReason), now)
}

func hasSurvivingDepositedHandoff(ctx context.Context, querier Querier, sessionID int64) (bool, error) {
	var waiting bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM handoffs
			WHERE session_id = $1 AND state = 'handoff_note' AND deposited_at IS NOT NULL
		)
	`, sessionID).Scan(&waiting); err != nil {
		return false, fmt.Errorf("check waiting handoff for session %d: %w", sessionID, err)
	}
	return waiting, nil
}
