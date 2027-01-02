package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.CrewThreadRepository = (*CrewRepo)(nil)

func (r *CrewRepo) RecordCrewThread(ctx context.Context, origin domain.CrewThreadOrigin) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, origin.ThreadID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), string(origin.Key),
		nonEmptyStringPtr(string(origin.OpenedBy))); err != nil {
		return fmt.Errorf("record the origin of thread %d: %w", origin.ThreadID, err)
	}
	return settleCrewWakes(ctx, QuerierFromContext(ctx, r.pool), r.crypto, `ct.thread_id = $1`, origin.ThreadID)
}

func (r *CrewRepo) FindCrewThread(ctx context.Context, threadID int64) (domain.CrewThreadOrigin, bool, error) {
	found, err := r.listCrewThreads(ctx, `ct.thread_id = $1`, threadID)
	if err != nil || len(found) == 0 {
		return domain.CrewThreadOrigin{}, false, err
	}
	return found[0], true, nil
}

func (r *CrewRepo) ListOpenCrewThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	return r.listCrewThreads(ctx, `ct.crew_id = $1 AND EXISTS (SELECT 1 FROM threads t WHERE t.id = ct.thread_id AND t.state = 'open')`, crewID)
}

func (r *CrewRepo) ListThreadAnswers(ctx context.Context, crewID, threadID int64) ([]domain.CrewAnswer, error) {
	return listThreadAnswers(ctx, QuerierFromContext(ctx, r.pool), crewID, threadID)
}

func (r *CrewRepo) listCrewThreads(ctx context.Context, whereSQL string, id int64) ([]domain.CrewThreadOrigin, error) {
	origins := []domain.CrewThreadOrigin{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		origin, err := r.scanCrewThread(rows)
		origins = append(origins, origin)
		return err
	}, `
		SELECT ct.thread_id, ct.crew_id, ct.structure_id, ct.version_number, ct.plan_object, ct.plan_key,
		       COALESCE(ct.opened_by_seat, ''), ct.plan_object = 'thread' AND ct.left_plan_at IS NULL,
		       t.state <> 'open', ct.linked_at,
		       st.owner_user_id, CASE WHEN ct.plan_object = 'template' THEN v.plan END, v.content_key_id
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		JOIN structures st ON st.id = ct.structure_id
		JOIN structure_versions v ON v.structure_id = ct.structure_id AND v.number = ct.version_number
		WHERE `+whereSQL+`
		ORDER BY ct.thread_id
	`, id); err != nil {
		return nil, fmt.Errorf("read the threads of a crew: %w", err)
	}
	return origins, nil
}

func (r *CrewRepo) scanCrewThread(rows pgx.Rows) (domain.CrewThreadOrigin, error) {
	var origin domain.CrewThreadOrigin
	var kind, key, seat string
	var ownerUserID int64
	var stored, keyID *string
	if err := rows.Scan(&origin.ThreadID, &origin.CrewID, &origin.StructureID, &origin.Version, &kind, &key, &seat, &origin.IsKept,
		&origin.IsClosed, &origin.LinkedAt, &ownerUserID, &stored, &keyID); err != nil {
		return origin, err
	}
	origin.Kind, origin.Key, origin.OpenedBy = domain.StructureObject(kind), domain.PlanThreadKey(key), domain.SeatKey(seat)
	var plan domain.StructurePlan
	if stored != nil {
		opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, *stored)
		if err != nil {
			return origin, fmt.Errorf("open the plan of thread %d: %w", origin.ThreadID, err)
		}
		if err := json.Unmarshal([]byte(opened), &plan); err != nil {
			return origin, fmt.Errorf("decode the plan of thread %d: %w", origin.ThreadID, err)
		}
	}
	return origin.PlannedIn(plan), nil
}
