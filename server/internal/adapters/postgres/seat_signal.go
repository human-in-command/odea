package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func holdsNoSeat(ctx context.Context, querier Querier, lineageID int64) (bool, error) {
	var none bool
	if err := querier.QueryRow(ctx, `
		SELECT NOT EXISTS (SELECT 1 FROM seat_holds WHERE lineage_id = $1 AND seat_key IS NOT NULL AND ended_at IS NULL)
	`, lineageID).Scan(&none); err != nil {
		return false, fmt.Errorf("read the seat of lineage %d: %w", lineageID, err)
	}
	return none, nil
}

func tellPlaceIsGone(ctx context.Context, querier Querier, crypto contentCrypto, sessionID, lineageID int64, endedAt time.Time, arrival domain.SeatArrival, now time.Time) error {
	var told bool
	var session string
	var launcherID *int64
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sessions relay WHERE relay.lineage_id = $2 AND relay.id <> $1 AND relay.started_at > $3),
		       a.name || '@' || m.name || '#' || s.code,
		       COALESCE(
		           (SELECT act.requester_session_id
		            FROM sessions relay JOIN actions act ON act.id = relay.spawn_action_id
		            WHERE relay.lineage_id = $2 AND act.requester_session_id IS NOT NULL
		              AND NOT EXISTS (SELECT 1 FROM handoffs ho WHERE ho.action_id = act.id)
		            ORDER BY relay.id LIMIT 1),
		           (SELECT act.requester_session_id
		            FROM seat_holds h JOIN actions act ON act.id = h.action_id
		            WHERE h.lineage_id = $2 AND act.requester_session_id IS NOT NULL
		            ORDER BY h.id DESC LIMIT 1))
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1
	`, sessionID, lineageID, endedAt).Scan(&told, &session, &launcherID); err != nil {
		return fmt.Errorf("read who launched session %d: %w", sessionID, err)
	}
	if told {
		return nil
	}
	if err := signalCurrentRelay(ctx, querier, crypto, sessionID, arrival.LineToResumed(), now); err != nil || launcherID == nil {
		return err
	}
	return signalCurrentRelay(ctx, querier, crypto, *launcherID, arrival.LineToLauncherOfResumed(session), now)
}

func (r *OrchestrationRepo) SignalCurrentRelay(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalCurrentRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, line, now)
}

const keepsItsPlaceSQL = `(relay.ended_at IS NULL OR EXISTS (
	SELECT 1 FROM handoffs asleep WHERE asleep.session_id = relay.id AND asleep.state IN ('hibernated', 'launch')))`

func signalCurrentRelay(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, line string, now time.Time) error {
	return signalRelay(ctx, querier, crypto, sessionID, `relay.ended_at IS NULL`, line, now)
}

func signalRelay(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, conditionSQL, line string, now time.Time) error {
	var relayID, agentID int64
	err := querier.QueryRow(ctx, `
		SELECT relay.id, relay.agent_id
		FROM sessions s
		LEFT JOIN session_lineages l ON l.id = s.lineage_id
		JOIN sessions relay ON relay.id = COALESCE(l.current_session_id, s.id)
		WHERE s.id = $1 AND `+conditionSQL, sessionID).Scan(&relayID, &agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the current relay of session %d: %w", sessionID, err)
	}
	sealed, keyID, err := crypto.sealBreadcrumbLine(ctx, querier, agentID, nil, line)
	if err != nil {
		return fmt.Errorf("seal a signal for session %d: %w", relayID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO breadcrumbs (to_agent, to_session, kind, line, created_at, content_key_id)
		VALUES ($1, $2, 'signal', $3, $4, $5)
	`, agentID, relayID, sealed, now, keyID); err != nil {
		return fmt.Errorf("signal session %d: %w", relayID, err)
	}
	return nil
}
