package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *StructureObservationRepo) ReadOpenSeatsOf(ctx context.Context, ownerUserID, readerSessionID int64) ([]domain.OpenSeatEntry, error) {
	var entries []domain.OpenSeatEntry
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var crewID int64
		var crewName, storedPlan, storedPurpose string
		var crewKeyID, versionKeyID *string
		if err := rows.Scan(&crewID, &crewName, &crewKeyID, &storedPlan, &storedPurpose, &versionKeyID); err != nil {
			return err
		}
		openedName, err := r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), crewKeyID, crewName)
		if err != nil {
			return fmt.Errorf("open crews.name %d: %w", crewID, err)
		}
		plan, purpose, err := r.openFollowedVersion(ownerUserID, versionKeyID, storedPlan, storedPurpose)
		if err != nil {
			return fmt.Errorf("open the version followed by crew %d: %w", crewID, err)
		}
		entries = append(entries, domain.OpenSeatsFor(crewID, openedName, purpose, plan, domain.PlanPartyOwnerAgents)...)
		return nil
	}, `
		SELECT c.id, c.name, c.content_key_id, v.plan, v.purpose, v.content_key_id
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE st.owner_user_id = $1 AND c.removed_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM availabilities WHERE liaison_session_id = $2 AND revoked_at IS NULL)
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
