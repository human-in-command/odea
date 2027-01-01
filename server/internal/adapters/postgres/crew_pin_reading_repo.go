package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

var _ contentports.CrewPinRepository = (*ContentRepo)(nil)

func (r *ContentRepo) ListCrewPins(ctx context.Context, threadID, sessionID int64) ([]domain.CrewPinReading, error) {
	return listCrewPins(ctx, QuerierFromContext(ctx, r.pool), threadID, sessionID)
}

func listCrewPins(ctx context.Context, querier Querier, threadID, sessionID int64) ([]domain.CrewPinReading, error) {
	facts := domain.CrewPinReading{Origin: domain.StructureOrigin{Constraint: string(domain.PlanThreadConstraintDocuments)}}
	var kind string
	err := querier.QueryRow(ctx, `
		SELECT ct.crew_id, ct.plan_object, ct.plan_key, st.owner_user_id, ct.left_plan_at IS NULL AND c.removed_at IS NULL,
		       `+holdsCrewSeatSQL("ct.crew_id")+`,
		       EXISTS (
		           SELECT 1 FROM thread_participants tp
		           JOIN sessions s ON s.agent_id = tp.agent_id
		           WHERE tp.thread_id = ct.thread_id AND s.id = $2 AND (tp.session_id IS NULL OR tp.session_id = s.id)
		       )
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = ct.structure_id
		WHERE ct.thread_id = $1
	`, threadID, sessionID).Scan(&facts.Origin.CrewID, &kind, &facts.Origin.Key, &facts.Audience.OwnerUserID, &facts.IsKept,
		&facts.Audience.HoldsSeat, &facts.TakesPart)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read who reads the pins of thread %d: %w", threadID, err)
	}
	facts.Origin.Kind = domain.StructureObject(kind)
	var readings []domain.CrewPinReading
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		reading := facts
		if err := rows.Scan(&reading.DocumentID, &reading.SourceThreadID, &reading.PinnedAt, &reading.Origin.StructureID,
			&reading.Origin.Version, &reading.IsReadByOwner); err != nil {
			return err
		}
		readings = append(readings, reading)
		return nil
	}, `
		SELECT d.id, d.thread_id, p.pinned_at, p.structure_id, p.version_number, EXISTS (
			SELECT 1 FROM deck_threads dt JOIN threads t ON t.id = dt.thread_id
			WHERE dt.deck_id = d.id AND `+visibleDeckThreadSQL+`
		)
		FROM crew_thread_pins p
		JOIN decks d ON d.id = p.document_id
		WHERE p.thread_id = $2
		ORDER BY p.document_key
	`, facts.Audience.OwnerUserID, threadID); err != nil {
		return nil, fmt.Errorf("list the pins of thread %d: %w", threadID, err)
	}
	return readings, nil
}
