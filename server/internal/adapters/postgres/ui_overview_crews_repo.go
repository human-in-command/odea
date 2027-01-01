package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *UIRepo) ListOverviewCrews(ctx context.Context, ownerUserID int64, threadIDs, sessionIDs []int64) ([]domain.SeenCrew, error) {
	var crews []domain.SeenCrew
	var unreadable []error
	err := eachRow(ctx, r.q(ctx), func(rows pgx.Rows) error {
		seen := domain.SeenCrew{Audience: domain.CrewAudience{OwnerUserID: ownerUserID}}
		var sealed sealedCrew
		var holderIDs []int64
		var seatKeys []string
		if err := rows.Scan(&seen.Crew.CrewID, &seen.Crew.StructureID, &sealed.name, &sealed.nameKeyID,
			&sealed.structureName, &sealed.plan, &sealed.versionKeyID, &seen.ThreadIDs, &holderIDs, &seatKeys); err != nil {
			return err
		}
		if err := r.crypto.openCrew(&seen.Crew, ownerUserID, sealed); err != nil {
			unreadable = append(unreadable, err)
			return nil
		}
		seen.Crew.HeldSeats = make(map[int64]domain.SeatKey, len(holderIDs))
		for index, holderID := range holderIDs {
			seen.Crew.HeldSeats[holderID] = domain.SeatKey(seatKeys[index])
		}
		crews = append(crews, seen)
		return nil
	}, `
		SELECT c.id, c.structure_id, c.name, c.content_key_id, v.name, v.plan, v.content_key_id,
		       shown.thread_ids, held.session_ids, held.seat_keys
		FROM structures st
		JOIN crews c ON c.structure_id = st.id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		CROSS JOIN LATERAL (
			SELECT array_agg(ct.thread_id) AS thread_ids
			FROM crew_threads ct
			WHERE ct.crew_id = c.id AND ct.thread_id = ANY($2)
		) shown
		CROSS JOIN LATERAL (
			SELECT array_agg(relay.current_session_id ORDER BY h.id) AS session_ids,
			       array_agg(h.seat_key ORDER BY h.id) AS seat_keys
			FROM seat_holds h
			JOIN session_lineages relay ON relay.id = h.lineage_id
			WHERE h.crew_id = c.id AND c.removed_at IS NULL AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
			  AND relay.current_session_id = ANY($3)
		) held
		WHERE st.owner_user_id = $1 AND (shown.thread_ids IS NOT NULL OR held.session_ids IS NOT NULL)
		ORDER BY c.id
	`, ownerUserID, threadIDs, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list the crews shown in the overview of user %d: %w", ownerUserID, err)
	}
	return crews, errors.Join(unreadable...)
}
