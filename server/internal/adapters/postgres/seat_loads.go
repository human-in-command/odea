package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) ListSeatLoads(ctx context.Context, crewID int64, seats []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error) {
	type holder struct {
		seat                          domain.SeatKey
		lineageID, agentID, sessionID int64
		since                         time.Time
		session                       string
	}
	querier := QuerierFromContext(ctx, r.pool)
	keys := make([]string, 0, len(seats))
	for _, seat := range seats {
		keys = append(keys, string(seat))
	}
	var holders []holder
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var found holder
		var seat string
		if err := rows.Scan(&seat, &found.lineageID, &found.agentID, &found.sessionID, &found.since, &found.session); err != nil {
			return err
		}
		found.seat = domain.SeatKey(seat)
		holders = append(holders, found)
		return nil
	}, `
		SELECT h.seat_key, l.id, s.agent_id, s.id, h.started_at, a.name || '@' || m.name || '#' || s.code
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions s ON s.id = l.current_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE h.crew_id = $1 AND h.seat_key = ANY($2::text[]) AND h.ended_at IS NULL
		ORDER BY h.started_at, h.id
	`, crewID, keys); err != nil {
		return nil, fmt.Errorf("list who holds the seats under another in crew %d: %w", crewID, err)
	}
	loads := map[domain.SeatKey][]domain.SeatHolderLoad{}
	for _, found := range holders {
		load, err := readSeatLoad(ctx, querier, found.lineageID, found.since)
		if err != nil {
			return nil, err
		}
		open, err := countWelcomeRequests(ctx, querier, found.agentID, found.sessionID)
		if err != nil {
			return nil, err
		}
		loads[found.seat] = append(loads[found.seat], domain.SeatHolderLoad{Session: found.session, OpenRequests: open, Load: load})
	}
	return loads, nil
}
