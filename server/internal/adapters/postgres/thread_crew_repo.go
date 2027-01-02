package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *MessagingRepo) GetThreadCrewAudience(ctx context.Context, threadID, sessionID int64) (*domain.CrewAudience, error) {
	var audience domain.CrewAudience
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id, c.removed_at IS NULL AND `+holdsCrewSeatSQL("c.id")+`,
		       ct.plan_object = 'template' AND t.team_id IS NOT NULL
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE ct.thread_id = $1
	`, threadID, sessionID).Scan(&audience.OwnerUserID, &audience.HoldsSeat, &audience.IsForOutside)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read who sees the crew of thread %d: %w", threadID, err)
	}
	return &audience, nil
}

func (r *MessagingRepo) GetThreadCrew(ctx context.Context, threadID int64) (*domain.ThreadCrew, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var crew domain.ThreadCrew
	var ownerUserID int64
	var crewName, structureName, plan string
	var crewKeyID, versionKeyID *string
	err := querier.QueryRow(ctx, `
		SELECT c.id, c.structure_id, st.owner_user_id, c.name, c.content_key_id, v.name, v.plan, v.content_key_id
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE ct.thread_id = $1
	`, threadID).Scan(&crew.CrewID, &crew.StructureID, &ownerUserID, &crewName, &crewKeyID, &structureName, &plan, &versionKeyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the crew of thread %d: %w", threadID, err)
	}
	sealed := sealedCrew{name: crewName, nameKeyID: crewKeyID, structureName: structureName, plan: plan, versionKeyID: versionKeyID}
	if err := r.crypto.openCrew(&crew, ownerUserID, sealed); err != nil {
		return nil, err
	}
	crew.HeldSeats, err = listSeatsHeldInThread(ctx, querier, threadID, crew.CrewID)
	return &crew, err
}

type sealedCrew struct {
	name, structureName, plan string
	nameKeyID, versionKeyID   *string
}

func (c contentCrypto) openCrew(crew *domain.ThreadCrew, ownerUserID int64, sealed sealedCrew) error {
	var err error
	if crew.CrewName, err = c.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), sealed.nameKeyID, sealed.name); err != nil {
		return fmt.Errorf("open crews.name %d: %w", crew.CrewID, err)
	}
	if crew.StructureName, err = c.readContentText(domain.OwnerContentScope("structure_versions", "name", ownerUserID), sealed.versionKeyID, sealed.structureName); err != nil {
		return fmt.Errorf("open the name of the structure of crew %d: %w", crew.CrewID, err)
	}
	opened, err := c.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), sealed.versionKeyID, sealed.plan)
	if err != nil {
		return fmt.Errorf("open the plan of crew %d: %w", crew.CrewID, err)
	}
	if err := json.Unmarshal([]byte(opened), &crew.Plan); err != nil {
		return fmt.Errorf("decode the plan of crew %d: %w", crew.CrewID, err)
	}
	return nil
}

func listSeatsHeldInThread(ctx context.Context, querier Querier, threadID, crewID int64) (map[int64]domain.SeatKey, error) {
	held := map[int64]domain.SeatKey{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var sessionID int64
		var seat string
		if err := rows.Scan(&sessionID, &seat); err != nil {
			return err
		}
		held[sessionID] = domain.SeatKey(seat)
		return nil
	}, `
		SELECT relay.current_session_id, h.seat_key
		FROM seat_holds h
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN session_lineages relay ON relay.id = h.lineage_id
		JOIN thread_participants present ON present.session_id = relay.current_session_id AND present.thread_id = $1
		WHERE h.crew_id = $2 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
	`, threadID, crewID); err != nil {
		return nil, fmt.Errorf("list the seats of crew %d held in thread %d: %w", crewID, threadID, err)
	}
	return held, nil
}
