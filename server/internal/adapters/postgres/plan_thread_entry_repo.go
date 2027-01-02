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
	var kind, key, seat, stored string
	var planKeyID *string
	var hasLeft bool
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id, ct.plan_object, ct.plan_key, v.plan, v.content_key_id, COALESCE(mine.seat_key, ''),
		       EXISTS (
			SELECT 1 FROM thread_participants p
			JOIN session_lineages other ON other.current_session_id = p.session_id
			JOIN seat_holds beside ON beside.lineage_id = other.id
			WHERE p.thread_id = ct.thread_id AND other.id <> mine.lineage_id
			  AND beside.crew_id = c.id AND beside.seat_key = mine.seat_key AND beside.ended_at IS NULL
		       ), ct.left_plan_at IS NOT NULL
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		LEFT JOIN LATERAL (
			SELECT held.seat_key, held.lineage_id FROM sessions seated
			JOIN session_lineages relay ON relay.id = seated.lineage_id AND relay.current_session_id = seated.id
			JOIN seat_holds held ON held.lineage_id = relay.id
			WHERE seated.id = $2 AND seated.ended_at IS NULL
			  AND held.crew_id = c.id AND held.seat_key IS NOT NULL AND held.ended_at IS NULL
			LIMIT 1
		) mine ON TRUE
		WHERE ct.thread_id = $1 AND (ct.left_plan_at IS NULL OR ct.linked_at IS NOT NULL) AND c.removed_at IS NULL
	`, threadID, sessionID).Scan(&entry.OwnerUserID, &kind, &key, &stored, &planKeyID, &seat, &entry.HasColleague, &hasLeft)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PlanThreadEntry{}, false, nil
	}
	if err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("read who the plan of thread %d names: %w", threadID, err)
	}
	linked, err := readLinkedThreads(ctx, QuerierFromContext(ctx, r.pool), []int64{threadID}, 0)
	if err != nil {
		return domain.PlanThreadEntry{}, false, err
	}
	entry.Approval = linked[threadID].approval
	entry.Kind, entry.Key, entry.HeldSeat = domain.StructureObject(kind), domain.PlanThreadKey(key), domain.SeatKey(seat)
	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", entry.OwnerUserID), planKeyID, stored)
	if err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("open the plan of thread %d: %w", threadID, err)
	}
	if err := json.Unmarshal([]byte(opened), &entry.Plan); err != nil {
		return domain.PlanThreadEntry{}, false, fmt.Errorf("decode the plan of thread %d: %w", threadID, err)
	}
	if hasLeft {
		entry.Key = ""
	}
	return entry, true, nil
}

func (r *MessagingRepo) FindAgentReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var limit int64
	err := querier.QueryRow(ctx, `
		SELECT COALESCE((SELECT max(there.reads_from) FROM thread_participants there WHERE there.thread_id = linked.thread_id AND there.agent_id = $2), 0)
		FROM crew_threads linked
		WHERE linked.thread_id = $1 AND linked.linked_at IS NOT NULL AND linked.left_plan_at IS NOT NULL AND `+pastGuardedSQL("linked"),
		threadID, agentID).Scan(&limit)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		bound, err := findThreadItemBound(ctx, querier, threadID, agentID, sessionID)
		return bound.FirstMessageID, err
	case err != nil:
		return 0, fmt.Errorf("read the limit of agent %d in thread %d: %w", agentID, threadID, err)
	case limit > 0:
		return limit, nil
	}
	return launchedReadsFrom(ctx, querier, threadID, sessionID, 0)
}
