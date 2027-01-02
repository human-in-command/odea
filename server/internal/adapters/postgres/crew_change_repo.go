package postgres

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const crewHeadsToSQL = `COALESCE((
	SELECT ch.structure_id = $1 AND ch.gesture <> 'remove'
	FROM structure_change_crews touched JOIN structure_changes ch ON ch.id = touched.change_id
	WHERE touched.crew_id = c.id AND touched.state = 'waiting'), c.structure_id = $1)`

func (r *CrewRepo) ListCrewsHeadingTo(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error) {
	return r.listCrews(ctx, ownerUserID, crewHeadsToSQL, structureID)
}

func (r *CrewRepo) LockStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error) {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		SELECT c.id FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE `+crewHeadsToSQL+` AND st.owner_user_id = $2 AND c.removed_at IS NULL
		ORDER BY c.id
		FOR NO KEY UPDATE OF c
	`, structureID, ownerUserID); err != nil {
		return nil, fmt.Errorf("lock the crews of structure %d: %w", structureID, err)
	}
	return r.ListCrewsHeadingTo(ctx, ownerUserID, structureID)
}

func (r *CrewRepo) LockCrew(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error) {
	if err := lockOwnedCrew(ctx, QuerierFromContext(ctx, r.pool), ownerUserID, crewID); err != nil {
		return domain.CrewAtWork{}, err
	}
	return r.GetCrewAtWork(ctx, ownerUserID, crewID)
}

func (r *CrewRepo) LockRepositoryCrews(ctx context.Context, ownerUserID, repositoryID int64) (int, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var locked int64
	err := querier.QueryRow(ctx, `
		SELECT id FROM repositories WHERE id = $1 AND owner_user_id = $2 FOR NO KEY UPDATE
	`, repositoryID, ownerUserID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock repository %d: %w", repositoryID, err)
	}
	var crews int
	if err := querier.QueryRow(ctx, `
		SELECT count(*) FROM crews WHERE repository_id = $1 AND removed_at IS NULL
	`, repositoryID).Scan(&crews); err != nil {
		return 0, fmt.Errorf("count the crews of repository %d: %w", repositoryID, err)
	}
	return crews, nil
}

func (r *CrewRepo) UpdateCrew(ctx context.Context, crew domain.Crew) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crews SET structure_id = $2, version_number = $3, mode = $4, removed_at = $5
		WHERE id = $1 AND removed_at IS NULL
	`, crew.ID, crew.StructureID, crew.Version, string(crew.Mode), crew.RemovedAt)
	if err == nil && tag.RowsAffected() == 0 {
		err = domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update crew %d: %w", crew.ID, err)
	}
	return nil
}

func (r *CrewRepo) ListSeatSessions(ctx context.Context, crewID int64) (map[domain.SeatKey][]int64, error) {
	sessions := map[domain.SeatKey][]int64{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var seat string
		var sessionID int64
		if err := rows.Scan(&seat, &sessionID); err != nil {
			return err
		}
		sessions[domain.SeatKey(seat)] = append(sessions[domain.SeatKey(seat)], sessionID)
		return nil
	}, `
		SELECT h.seat_key, l.current_session_id
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL AND h.stops_since IS NULL
		ORDER BY h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("list the sessions in the seats of crew %d: %w", crewID, err)
	}
	return sessions, nil
}

func (r *CrewRepo) ListSeatHolders(ctx context.Context, crewID int64) (map[domain.SeatKey][]string, error) {
	return listSeatHolders(ctx, QuerierFromContext(ctx, r.pool), crewID)
}

func (r *CrewRepo) EndOtherSeatHolds(ctx context.Context, crewID int64, kept []domain.SeatKey, now time.Time) (map[domain.SeatKey][]int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	keys := make([]string, 0, len(kept))
	for _, key := range kept {
		keys = append(keys, string(key))
	}
	seats := map[int64]domain.SeatKey{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat *string
		var lineageID *int64
		if err := rows.Scan(&seat, &lineageID); err != nil {
			return err
		}
		if seat != nil && lineageID != nil {
			seats[*lineageID] = domain.SeatKey(*seat)
		}
		return nil
	}, `
		UPDATE seat_holds SET ended_at = $3, end_reason = $4
		WHERE crew_id = $1 AND ended_at IS NULL AND COALESCE(seat_key, counts_for_key) <> ALL($2::text[])
		  AND stops_since IS NULL
		RETURNING seat_key, lineage_id
	`, crewID, keys, now, string(domain.SeatHoldFreedByOwner)); err != nil {
		return nil, fmt.Errorf("free the removed seats of crew %d: %w", crewID, err)
	}
	freed := map[domain.SeatKey][]int64{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var lineageID, sessionID int64
		if err := rows.Scan(&lineageID, &sessionID); err != nil {
			return err
		}
		freed[seats[lineageID]] = append(freed[seats[lineageID]], sessionID)
		return nil
	}, `
		SELECT id, current_session_id FROM session_lineages WHERE id = ANY($1::bigint[]) ORDER BY id
	`, slices.Collect(maps.Keys(seats))); err != nil {
		return nil, fmt.Errorf("list the sessions that leave the seats of crew %d: %w", crewID, err)
	}
	return freed, nil
}

func (r *CrewRepo) TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalCurrentRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, line, now)
}

func (r *CrewRepo) GetStructureCaller(ctx context.Context, ownerUserID, sessionID int64) (domain.StructureCaller, error) {
	var caller domain.StructureCaller
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT s.repository_id, COALESCE(s.lineage_id, -s.id),
		       ARRAY(SELECT relay.id FROM sessions relay WHERE relay.id = s.id OR relay.lineage_id = s.lineage_id ORDER BY relay.id),
		       COALESCE((SELECT h.crew_id FROM seat_holds h JOIN crews c ON c.id = h.crew_id WHERE h.lineage_id = s.lineage_id AND h.ended_at IS NULL AND h.stops_since IS NULL AND c.removed_at IS NULL), 0),
		       COALESCE((SELECT h.seat_key FROM seat_holds h JOIN crews c ON c.id = h.crew_id WHERE h.lineage_id = s.lineage_id AND h.ended_at IS NULL AND h.stops_since IS NULL AND c.removed_at IS NULL), ''),
		       EXISTS (SELECT 1 FROM availabilities av WHERE av.liaison_session_id = s.id AND av.revoked_at IS NULL)
		FROM sessions s
		WHERE s.id = $1 AND s.ended_at IS NULL AND `+sessionOwnerUserIDSQL("$1")+` = $2
	`, sessionID, ownerUserID).Scan(&caller.RepositoryID, &caller.Lineage, &caller.Sessions, &caller.CrewID, &caller.Seat, &caller.IsLiaison)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.StructureCaller{}, fmt.Errorf("read the crew of session %d: %w", sessionID, err)
	}
	return caller, nil
}
