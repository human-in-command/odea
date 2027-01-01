package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.OpenSeatReader = (*StructureObservationRepo)(nil)

func (r *StructureObservationRepo) ReadOpenSeatsOf(ctx context.Context, ownerUserID, readerSessionID int64) ([]domain.OpenSeatEntry, error) {
	var entries []domain.OpenSeatEntry
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var crewID int64
		var crewName, storedPlan, storedPurpose string
		var keyID *string
		if err := rows.Scan(&crewID, &crewName, &storedPlan, &storedPurpose, &keyID); err != nil {
			return err
		}
		plan, purpose, err := r.openFollowedVersion(ownerUserID, keyID, storedPlan, storedPurpose)
		if err != nil {
			return fmt.Errorf("open the version followed by crew %d: %w", crewID, err)
		}
		entries = append(entries, domain.OpenSeatsFor(crewID, crewName, purpose, plan, domain.PlanPartyOwnerAgents)...)
		return nil
	}, `
		SELECT c.id, c.name, v.plan, v.purpose, v.content_key_id
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE st.owner_user_id = $1 AND c.removed_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM availabilities WHERE liaison_session_id = $2)
		ORDER BY c.id
	`, ownerUserID, readerSessionID); err != nil {
		return nil, fmt.Errorf("read the open seats of owner %d: %w", ownerUserID, err)
	}
	return entries, nil
}

func (r *StructureObservationRepo) openFollowedVersion(ownerUserID int64, keyID *string, storedPlan, storedPurpose string) (domain.StructurePlan, string, error) {
	var plan domain.StructurePlan
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, storedPlan)
	if err != nil {
		return plan, "", err
	}
	if err := json.Unmarshal([]byte(opened), &plan); err != nil {
		return plan, "", err
	}
	purpose, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "purpose", ownerUserID), keyID, storedPurpose)
	return plan, purpose, err
}
