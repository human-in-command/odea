package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.PlanThreadEntryRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) FindPlanThreadEntry(ctx context.Context, threadID, sessionID int64) (domain.PlanThreadEntry, bool, error) {
	var entry domain.PlanThreadEntry
	var key, seat, stored string
	var planKeyID *string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id, ct.plan_key, v.plan, v.content_key_id, COALESCE((
			SELECT held.seat_key FROM sessions seated
			JOIN session_lineages relay ON relay.id = seated.lineage_id AND relay.current_session_id = seated.id
			JOIN seat_holds held ON held.lineage_id = relay.id
			WHERE seated.id = $2 AND seated.ended_at IS NULL
			  AND held.crew_id = c.id AND held.seat_key IS NOT NULL AND held.ended_at IS NULL
			LIMIT 1
		), '')
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE ct.thread_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
	`, threadID, sessionID).Scan(&entry.OwnerUserID, &key, &stored, &planKeyID, &seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PlanThreadEntry{}, false, nil
	}
	if err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("read who the plan of thread %d names: %w", threadID, err)
	}
	entry.Key, entry.HeldSeat = domain.PlanThreadKey(key), domain.SeatKey(seat)
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", entry.OwnerUserID), planKeyID, stored)
	if err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("open the plan of thread %d: %w", threadID, err)
	}
	if err := json.Unmarshal([]byte(opened), &entry.Plan); err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("decode the plan of thread %d: %w", threadID, err)
	}
	return entry, true, nil
}
