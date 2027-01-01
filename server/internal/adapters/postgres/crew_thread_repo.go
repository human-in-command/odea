package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.CrewThreadRepository = (*CrewRepo)(nil)

const crewThreadColumns = `ct.thread_id, ct.crew_id, ct.structure_id, ct.version_number, ct.plan_object, ct.plan_key,
	COALESCE(ct.opened_by_seat, ''), ct.plan_object = 'thread' AND ct.left_plan_at IS NULL`

func (r *CrewRepo) RecordCrewThread(ctx context.Context, origin domain.CrewThreadOrigin) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, origin.ThreadID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), string(origin.Key),
		nonEmptyStringPtr(string(origin.OpenedBy))); err != nil {
		return fmt.Errorf("record the origin of thread %d: %w", origin.ThreadID, err)
	}
	return nil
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

func (r *CrewRepo) listCrewThreads(ctx context.Context, whereSQL string, id int64) ([]domain.CrewThreadOrigin, error) {
	origins := []domain.CrewThreadOrigin{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var origin domain.CrewThreadOrigin
		var kind, key, seat string
		if err := rows.Scan(&origin.ThreadID, &origin.CrewID, &origin.StructureID, &origin.Version, &kind, &key, &seat, &origin.IsKept); err != nil {
			return err
		}
		origin.Kind, origin.Key, origin.OpenedBy = domain.StructureObject(kind), domain.PlanThreadKey(key), domain.SeatKey(seat)
		origins = append(origins, origin)
		return nil
	}, `SELECT `+crewThreadColumns+` FROM crew_threads ct WHERE `+whereSQL+` ORDER BY ct.thread_id`, id); err != nil {
		return nil, fmt.Errorf("read the threads of a crew: %w", err)
	}
	return origins, nil
}
