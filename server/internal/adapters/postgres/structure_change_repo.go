package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) RecordStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord) error {
	reason, keyID, err := r.crypto.sealOptionalContentTextPtr(domain.OwnerContentScope("structure_changes", "reason", ownerUserID), nonEmptyStringPtr(change.Reason))
	if err != nil {
		return fmt.Errorf("seal structure_changes.reason: %w", err)
	}
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		var changeID int64
		if err := querier.QueryRow(txCtx, `
			INSERT INTO structure_changes (structure_id, version_number, gesture, author_session_id, reason, content_key_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id
		`, change.StructureID, change.Version, string(change.Gesture), change.AuthorSessionID, reason, keyID, change.CreatedAt).Scan(&changeID); err != nil {
			return fmt.Errorf("record a change of structure %d: %w", change.StructureID, err)
		}
		for _, crew := range change.Crews {
			var formerStructureID *int64
			var formerVersion *int
			if crew.FormerStructureID > 0 {
				formerStructureID, formerVersion = &crew.FormerStructureID, &crew.FormerVersion
			}
			if _, err := querier.Exec(txCtx, `
				INSERT INTO structure_change_crews (change_id, crew_id, former_structure_id, former_version_number, former_mode, mode)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, changeID, crew.CrewID, formerStructureID, formerVersion, nonEmptyStringPtr(string(crew.FormerMode)), string(crew.Mode)); err != nil {
				return fmt.Errorf("record crew %d in change %d: %w", crew.CrewID, changeID, err)
			}
		}
		return nil
	})
}

func (r *CrewRepo) ListStructureChanges(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureChangeRecord, error) {
	changes := []domain.StructureChangeRecord{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var change domain.StructureChangeRecord
		var author domain.StructureAuthor
		var gesture string
		var reason, keyID *string
		if err := rows.Scan(&change.ID, &change.StructureID, &change.Version, &gesture, &reason, &keyID, &change.CreatedAt,
			&change.AuthorSessionID, &author.SessionCode, &author.Role, &author.Agent); err != nil {
			return err
		}
		change.Gesture = domain.CrewChangeGesture(gesture)
		var err error
		if change.Reason, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_changes", "reason", ownerUserID), keyID, reason); err != nil {
			return fmt.Errorf("open structure_changes.reason %d: %w", change.ID, err)
		}
		if change.AuthorSessionID != nil {
			author.SessionID = *change.AuthorSessionID
			change.Author = &author
		}
		changes = append(changes, change)
		return nil
	}, `
		SELECT ch.id, ch.structure_id, ch.version_number, ch.gesture, ch.reason, ch.content_key_id, ch.created_at, ch.author_session_id,
		       COALESCE(s.code, ''), COALESCE(s.role, ''), COALESCE(a.name || COALESCE('@' || m.name, ''), '')
		FROM structure_changes ch
		JOIN structures st ON st.id = ch.structure_id
		LEFT JOIN sessions s ON s.id = ch.author_session_id
		LEFT JOIN agents a ON a.id = s.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE st.owner_user_id = $1
		  AND (ch.structure_id = $2
		       OR EXISTS (SELECT 1 FROM structure_change_crews left_it WHERE left_it.change_id = ch.id AND left_it.former_structure_id = $2))
		ORDER BY ch.id DESC
	`, ownerUserID, structureID); err != nil {
		return nil, fmt.Errorf("read the changes of structure %d: %w", structureID, err)
	}
	return changes, r.loadChangedCrews(ctx, ownerUserID, changes)
}

func (r *CrewRepo) loadChangedCrews(ctx context.Context, ownerUserID int64, changes []domain.StructureChangeRecord) error {
	ids := make([]int64, len(changes))
	byID := make(map[int64]*domain.StructureChangeRecord, len(changes))
	for index := range changes {
		ids[index], byID[changes[index].ID] = changes[index].ID, &changes[index]
	}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var changeID int64
		var crew domain.StructureChangeCrew
		var name, formerMode, mode string
		var keyID *string
		if err := rows.Scan(&changeID, &crew.CrewID, &name, &keyID, &crew.FormerStructureID, &crew.FormerVersion, &formerMode, &mode); err != nil {
			return err
		}
		var err error
		if crew.CrewName, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open crews.name %d: %w", crew.CrewID, err)
		}
		crew.FormerMode, crew.Mode = domain.CrewMode(formerMode), domain.CrewMode(mode)
		byID[changeID].Crews = append(byID[changeID].Crews, crew)
		return nil
	}, `
		SELECT touched.change_id, c.id, c.name, c.content_key_id, COALESCE(touched.former_structure_id, 0),
		       COALESCE(touched.former_version_number, 0), COALESCE(touched.former_mode, ''), touched.mode
		FROM structure_change_crews touched
		JOIN crews c ON c.id = touched.crew_id
		WHERE touched.change_id = ANY($1::bigint[])
		ORDER BY touched.change_id, c.id
	`, ids); err != nil {
		return fmt.Errorf("read the crews of the changes: %w", err)
	}
	return nil
}
