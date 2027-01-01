package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) RecordStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord) (int64, error) {
	reason, reasonKeyID, err := r.crypto.sealOptionalContentTextPtr(domain.OwnerContentScope("structure_changes", "reason", ownerUserID), nonEmptyStringPtr(change.Reason))
	if err != nil {
		return 0, fmt.Errorf("seal structure_changes.reason: %w", err)
	}
	var crewName, nameKeyID, crewMode *string
	var repositoryID *int64
	if change.Setup != nil {
		if crewName, nameKeyID, err = r.crypto.sealOptionalContentTextPtr(domain.OwnerContentScope("structure_changes", "crew_name", ownerUserID), &change.Setup.Name); err != nil {
			return 0, fmt.Errorf("seal structure_changes.crew_name: %w", err)
		}
		crewMode, repositoryID = nonEmptyStringPtr(string(change.Setup.Mode)), change.Setup.RepositoryID
	}
	keyID := reasonKeyID
	if keyID == nil {
		keyID = nameKeyID
	}
	var base *int
	if change.BaseVersion > 0 {
		base = &change.BaseVersion
	}
	var changeID int64
	err = withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if err := querier.QueryRow(txCtx, `
			INSERT INTO structure_changes (structure_id, version_number, base_version_number, gesture, state, author_session_id,
			                               reason, crew_name, content_key_id, crew_repository_id, crew_mode, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id
		`, change.StructureID, change.Version, base, string(change.Gesture), string(change.State), change.AuthorSessionID,
			reason, crewName, keyID, repositoryID, crewMode, change.CreatedAt).Scan(&changeID); err != nil {
			return fmt.Errorf("record a change of structure %d: %w", change.StructureID, err)
		}
		return recordChangedCrews(txCtx, querier, changeID, change.Crews, change.CreatedAt)
	})
	return changeID, err
}

func recordChangedCrews(ctx context.Context, querier Querier, changeID int64, crews []domain.StructureChangeCrew, now time.Time) error {
	for _, crew := range crews {
		var formerStructureID *int64
		var formerVersion *int
		var settledAt *time.Time
		if crew.State == domain.CrewChangeApplied {
			settledAt = &now
		}
		if crew.FormerStructureID > 0 {
			formerStructureID, formerVersion = &crew.FormerStructureID, &crew.FormerVersion
		}
		if _, err := querier.Exec(ctx, `
			INSERT INTO structure_change_crews (change_id, crew_id, former_structure_id, former_version_number, former_mode, mode, state, settled_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, changeID, crew.CrewID, formerStructureID, formerVersion, nonEmptyStringPtr(string(crew.FormerMode)), string(crew.Mode),
			nonEmptyStringPtr(string(crew.State)), settledAt); err != nil {
			return fmt.Errorf("record crew %d in change %d: %w", crew.CrewID, changeID, err)
		}
	}
	return nil
}

func (r *CrewRepo) CloseStructureChange(ctx context.Context, ownerUserID int64, change domain.StructureChangeRecord, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		tag, err := querier.Exec(txCtx, `
			UPDATE structure_changes ch SET state = $3, closed_at = $4
			FROM structures st
			WHERE ch.id = $1 AND st.id = ch.structure_id AND st.owner_user_id = $2 AND ch.state = 'pending'
		`, change.ID, ownerUserID, string(change.State), now)
		if err == nil && tag.RowsAffected() == 0 {
			err = domain.ErrConflict
		}
		if err != nil {
			return fmt.Errorf("close the request %d about a structure: %w", change.ID, err)
		}
		if change.Answer != nil {
			reason, keyID, err := r.crypto.sealOptionalContentTextPtr(domain.OwnerContentScope("structure_change_answers", "reason", ownerUserID), nonEmptyStringPtr(change.Answer.Reason))
			if err != nil {
				return fmt.Errorf("seal structure_change_answers.reason: %w", err)
			}
			if _, err := querier.Exec(txCtx, `
				INSERT INTO structure_change_answers (change_id, answered_by, reason, content_key_id, answered_at) VALUES ($1, $2, $3, $4, $5)
			`, change.ID, ownerUserID, reason, keyID, change.Answer.AnsweredAt); err != nil {
				return fmt.Errorf("record the answer to the request %d about a structure: %w", change.ID, err)
			}
		}
		if change.State != domain.StructureChangeApplied {
			return nil
		}
		if _, err := querier.Exec(txCtx, `DELETE FROM structure_change_crews WHERE change_id = $1`, change.ID); err != nil {
			return fmt.Errorf("replace the crews of the request %d about a structure: %w", change.ID, err)
		}
		return recordChangedCrews(txCtx, querier, change.ID, change.Crews, now)
	})
}

func (r *CrewRepo) GetStructureChange(ctx context.Context, ownerUserID, changeID int64) (domain.StructureChangeRecord, error) {
	found, err := r.listStructureChanges(ctx, ownerUserID, `ch.id = $2`, changeID)
	if err == nil && len(found) == 0 {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.StructureChangeRecord{}, fmt.Errorf("read the change %d of a structure: %w", changeID, err)
	}
	return found[0], nil
}

func (r *CrewRepo) GetLastVersionChange(ctx context.Context, ownerUserID, structureID int64, number int) (domain.StructureChangeRecord, error) {
	found, err := r.listStructureChanges(ctx, ownerUserID, `ch.id = (
		SELECT max(asked.id) FROM structure_changes asked
		WHERE asked.structure_id = $2 AND asked.version_number = $3 AND asked.gesture IN ('edit_draft', 'validate'))`, structureID, number)
	if err == nil && len(found) == 0 {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.StructureChangeRecord{}, fmt.Errorf("read the last change of version %d of structure %d: %w", number, structureID, err)
	}
	return found[0], nil
}

func (r *CrewRepo) ListStructureChanges(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureChangeRecord, error) {
	changes, err := r.listStructureChanges(ctx, ownerUserID, `(ch.structure_id = $2
		OR EXISTS (SELECT 1 FROM structure_change_crews left_it WHERE left_it.change_id = ch.id AND left_it.former_structure_id = $2))`, structureID)
	if err != nil {
		return nil, fmt.Errorf("read the changes of structure %d: %w", structureID, err)
	}
	return changes, nil
}

func (r *CrewRepo) ListPendingStructureChanges(ctx context.Context, ownerUserID int64, structureIDs, crewIDs []int64) ([]domain.StructureChangeRecord, error) {
	pending, err := r.listStructureChanges(ctx, ownerUserID, `ch.state = 'pending'
		AND (($2::bigint[] IS NULL AND $3::bigint[] IS NULL) OR ch.structure_id = ANY($2::bigint[])
		     OR EXISTS (SELECT 1 FROM structure_change_crews asked WHERE asked.change_id = ch.id AND asked.crew_id = ANY($3::bigint[])))`, structureIDs, crewIDs)
	if err != nil {
		return nil, fmt.Errorf("read the requests about structures: %w", err)
	}
	return pending, nil
}

func (r *CrewRepo) listStructureChanges(ctx context.Context, ownerUserID int64, whereSQL string, args ...any) ([]domain.StructureChangeRecord, error) {
	changes := []domain.StructureChangeRecord{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		change, err := r.scanStructureChange(rows, ownerUserID)
		changes = append(changes, change)
		return err
	}, `
		SELECT ch.id, ch.structure_id, ch.version_number, COALESCE(ch.base_version_number, 0), ch.gesture, ch.state,
		       ch.reason, ch.crew_name, ch.content_key_id, ch.crew_repository_id, COALESCE(ch.crew_mode, ''), ch.created_at,
		       ch.author_session_id, COALESCE(s.code, ''), COALESCE(s.role, ''), COALESCE(a.name || COALESCE('@' || m.name, ''), ''),
		       COALESCE((SELECT latest.ended_at IS NOT NULL
		                        AND NOT EXISTS (SELECT 1 FROM handoffs next
		                                        WHERE next.session_id = latest.id AND next.state IN ('handoff_note', 'launch', 'hibernated'))
		                 FROM sessions latest
		                 WHERE latest.id = COALESCE((SELECT l.current_session_id FROM session_lineages l WHERE l.id = s.lineage_id), s.id)), false),
		       answer.reason, answer.content_key_id, answer.answered_at
		FROM structure_changes ch
		JOIN structures st ON st.id = ch.structure_id
		LEFT JOIN sessions s ON s.id = ch.author_session_id
		LEFT JOIN agents a ON a.id = s.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN structure_change_answers answer ON answer.change_id = ch.id
		WHERE st.owner_user_id = $1 AND `+whereSQL+`
		ORDER BY ch.id DESC
	`, append([]any{ownerUserID}, args...)...); err != nil {
		return nil, err
	}
	return changes, r.loadChangedCrews(ctx, ownerUserID, changes)
}

func (r *CrewRepo) scanStructureChange(rows pgx.Rows, ownerUserID int64) (domain.StructureChangeRecord, error) {
	var change domain.StructureChangeRecord
	var author domain.StructureAuthor
	var gesture, state, mode string
	var reason, crewName, keyID, answerReason, answerKeyID *string
	var repositoryID *int64
	var answeredAt *time.Time
	if err := rows.Scan(&change.ID, &change.StructureID, &change.Version, &change.BaseVersion, &gesture, &state,
		&reason, &crewName, &keyID, &repositoryID, &mode, &change.CreatedAt,
		&change.AuthorSessionID, &author.SessionCode, &author.Role, &author.Agent, &change.AuthorIsGone,
		&answerReason, &answerKeyID, &answeredAt); err != nil {
		return change, err
	}
	change.Gesture, change.State = domain.CrewChangeGesture(gesture), domain.StructureChangeState(state)
	var err error
	if change.Reason, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_changes", "reason", ownerUserID), keyID, reason); err != nil {
		return change, fmt.Errorf("open structure_changes.reason %d: %w", change.ID, err)
	}
	if crewName != nil {
		change.Setup = &domain.StructureChangeSetup{RepositoryID: repositoryID, Mode: domain.CrewMode(mode)}
		if change.Setup.Name, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_changes", "crew_name", ownerUserID), keyID, crewName); err != nil {
			return change, fmt.Errorf("open structure_changes.crew_name %d: %w", change.ID, err)
		}
	}
	if answeredAt != nil {
		change.Answer = &domain.StructureChangeAnswer{AnsweredAt: *answeredAt}
		if change.Answer.Reason, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("structure_change_answers", "reason", ownerUserID), answerKeyID, answerReason); err != nil {
			return change, fmt.Errorf("open structure_change_answers.reason of change %d: %w", change.ID, err)
		}
	}
	if change.AuthorSessionID != nil {
		author.SessionID = *change.AuthorSessionID
		change.Author = &author
	}
	return change, nil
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
		var name, formerMode, mode, state string
		var keyID *string
		if err := rows.Scan(&changeID, &crew.CrewID, &name, &keyID, &crew.FormerStructureID, &crew.FormerVersion, &formerMode, &mode, &state, &crew.SettledAt); err != nil {
			return err
		}
		var err error
		if crew.CrewName, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), keyID, name); err != nil {
			return fmt.Errorf("open crews.name %d: %w", crew.CrewID, err)
		}
		crew.FormerMode, crew.Mode, crew.State = domain.CrewMode(formerMode), domain.CrewMode(mode), domain.CrewChangeState(state)
		byID[changeID].Crews = append(byID[changeID].Crews, crew)
		return nil
	}, `
		SELECT touched.change_id, c.id, c.name, c.content_key_id, COALESCE(touched.former_structure_id, 0),
		       COALESCE(touched.former_version_number, 0), COALESCE(touched.former_mode, ''), touched.mode, COALESCE(touched.state, ''), touched.settled_at
		FROM structure_change_crews touched
		JOIN crews c ON c.id = touched.crew_id
		WHERE touched.change_id = ANY($1::bigint[])
		ORDER BY touched.change_id, c.id
	`, ids); err != nil {
		return fmt.Errorf("read the crews of the changes: %w", err)
	}
	return nil
}
