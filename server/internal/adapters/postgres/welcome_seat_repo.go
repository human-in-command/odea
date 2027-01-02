package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.WelcomeSeatRepository = (*SessionRepo)(nil)

func (r *SessionRepo) GetWelcomeSeat(ctx context.Context, ownerUserID, sessionID int64) (*domain.WelcomeSeat, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var crewID, lineageID int64
	var since time.Time
	var seat, crew, structure, stored string
	var crewKeyID, versionKeyID *string
	err := querier.QueryRow(ctx, `
		SELECT c.id, l.id, h.started_at, h.seat_key, c.name, c.content_key_id, v.name, v.plan, v.content_key_id
		FROM session_lineages l
		JOIN seat_holds h ON h.lineage_id = l.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL AND h.stops_since IS NULL
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE l.current_session_id = $1 AND st.owner_user_id = $2
	`, sessionID, ownerUserID).Scan(&crewID, &lineageID, &since, &seat, &crew, &crewKeyID, &structure, &stored, &versionKeyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the seat of session %d: %w", sessionID, err)
	}
	held := domain.WelcomeSeat{Seat: domain.SeatKey(seat)}
	if held.Crew, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), crewKeyID, crew); err != nil {
		return nil, fmt.Errorf("open crews.name %d: %w", crewID, err)
	}
	if held.Structure, err = r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), versionKeyID, structure); err != nil {
		return nil, fmt.Errorf("open the name of the structure of crew %d: %w", crewID, err)
	}
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), versionKeyID, stored)
	if err != nil {
		return nil, fmt.Errorf("open the plan of crew %d: %w", crewID, err)
	}
	if err := json.Unmarshal([]byte(opened), &held.Plan); err != nil {
		return nil, fmt.Errorf("decode the plan of crew %d: %w", crewID, err)
	}
	if held.Holders, err = listSeatHolders(ctx, querier, crewID); err != nil {
		return nil, err
	}
	if held.PendingHolders, err = listPendingSeatHolders(ctx, querier, crewID); err != nil {
		return nil, err
	}
	if held.Load, err = readSeatLoad(ctx, querier, lineageID, since); err != nil {
		return nil, err
	}
	return &held, nil
}

func listSeatHolders(ctx context.Context, querier Querier, crewID int64) (map[domain.SeatKey][]string, error) {
	holders := map[domain.SeatKey][]string{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat, session string
		if err := rows.Scan(&seat, &session); err != nil {
			return err
		}
		holders[domain.SeatKey(seat)] = append(holders[domain.SeatKey(seat)], session)
		return nil
	}, `
		SELECT h.seat_key, a.name || '@' || m.name || '#' || s.code
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions s ON s.id = l.current_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		ORDER BY h.started_at, h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("list who holds the seats of crew %d: %w", crewID, err)
	}
	return holders, nil
}

func listPendingSeatHolders(ctx context.Context, querier Querier, crewID int64) (map[domain.SeatKey]int, error) {
	pending := map[domain.SeatKey]int{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		var count int
		if err := rows.Scan(&seat, &count); err != nil {
			return err
		}
		pending[domain.SeatKey(seat)] = count
		return nil
	}, `
		SELECT h.seat_key, count(*)::int
		FROM seat_holds h
		WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.lineage_id IS NULL AND h.action_id IS NOT NULL AND h.ended_at IS NULL
		GROUP BY h.seat_key
	`, crewID); err != nil {
		return nil, fmt.Errorf("list pending seat launches of crew %d: %w", crewID, err)
	}
	return pending, nil
}
