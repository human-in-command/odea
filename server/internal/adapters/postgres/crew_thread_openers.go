package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type sealedCrewPlan struct {
	ownerUserID int64
	stored      string
	keyID       *string
}

func (r *CrewRepo) openCrewPlan(sealed sealedCrewPlan) (domain.StructurePlan, error) {
	var plan domain.StructurePlan
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", sealed.ownerUserID), sealed.keyID, sealed.stored)
	if err != nil {
		return plan, fmt.Errorf("open a plan: %w", err)
	}
	if err := json.Unmarshal([]byte(opened), &plan); err != nil {
		return plan, fmt.Errorf("decode a plan: %w", err)
	}
	return plan, nil
}

func (r *CrewRepo) placeOpeners(ctx context.Context, origins []domain.CrewThreadOrigin) error {
	sealed, plans := map[int64][]sealedCrewPlan{}, map[int64][]domain.StructurePlan{}
	for index := range origins {
		origin := &origins[index]
		if origin.Kind != domain.StructureObjectTemplate || origin.OpenedBy == "" {
			continue
		}
		if _, isRead := sealed[origin.CrewID]; !isRead {
			followed, err := r.listFollowedPlans(ctx, origin.CrewID)
			if err != nil {
				return err
			}
			sealed[origin.CrewID] = followed
		}
		for number, followed := range sealed[origin.CrewID] {
			if number == len(plans[origin.CrewID]) {
				plan, err := r.openCrewPlan(followed)
				if err != nil {
					return fmt.Errorf("crew %d: %w", origin.CrewID, err)
				}
				plans[origin.CrewID] = append(plans[origin.CrewID], plan)
			}
			if origin.PlaceOpener(plans[origin.CrewID][number]) {
				break
			}
		}
	}
	return nil
}

func (r *CrewRepo) listFollowedPlans(ctx context.Context, crewID int64) ([]sealedCrewPlan, error) {
	plans := []sealedCrewPlan{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var sealed sealedCrewPlan
		err := rows.Scan(&sealed.ownerUserID, &sealed.stored, &sealed.keyID)
		plans = append(plans, sealed)
		return err
	}, `
		WITH followed AS (
			SELECT structure_id, version_number, 'infinity'::timestamptz AS until, 0::bigint AS change_id FROM crews WHERE id = $1
			UNION ALL
			SELECT former_structure_id, former_version_number, settled_at, change_id FROM structure_change_crews
			WHERE crew_id = $1 AND state = 'applied' AND former_structure_id IS NOT NULL
		)
		SELECT st.owner_user_id, v.plan, v.content_key_id
		FROM followed
		JOIN structures st ON st.id = followed.structure_id
		JOIN structure_versions v ON v.structure_id = followed.structure_id AND v.number = followed.version_number
		ORDER BY followed.until DESC, followed.change_id DESC
	`, crewID); err != nil {
		return nil, fmt.Errorf("list the plans that crew %d followed: %w", crewID, err)
	}
	return plans, nil
}
