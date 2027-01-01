package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *CrewRepo) SettleCrewWakes(ctx context.Context, crewID int64) error {
	return settleCrewWakes(ctx, QuerierFromContext(ctx, r.pool), r.crypto, `ct.crew_id = $1`, crewID)
}

func settleSessionWakes(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64) error {
	return settleCrewWakes(ctx, querier, crypto, `tp.session_id = $1`, sessionID)
}

func takeSeat(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, now time.Time) error {
	if err := enterSeatThreads(ctx, querier, crypto, sessionID, now); err != nil {
		return err
	}
	if err := openPastToApprovedSeats(ctx, querier, `tp.session_id = $1`, sessionID); err != nil {
		return err
	}
	return settleSessionWakes(ctx, querier, crypto, sessionID)
}

type crewPlans struct {
	querier Querier
	crypto  contentCrypto
	read    map[int64]domain.StructurePlan
}

func (plans crewPlans) planOf(ctx context.Context, ownerUserID, crewID int64) (domain.StructurePlan, error) {
	if plan, known := plans.read[crewID]; known {
		return plan, nil
	}
	plan, _, err := readCrewPlan(ctx, plans.querier, plans.crypto, ownerUserID, crewID)
	plans.read[crewID] = plan
	return plan, err
}

func settleCrewWakes(ctx context.Context, querier Querier, crypto contentCrypto, whereSQL string, scopeID int64) error {
	type present struct {
		participantID, crewID, ownerUserID int64
		isWokenByAll, isPlanned            bool
		participation                      domain.CrewParticipation
	}
	var everyone []present
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var read present
		var kind, key, seat string
		if err := rows.Scan(&read.participantID, &read.crewID, &read.ownerUserID, &read.isWokenByAll, &read.isPlanned,
			&kind, &key, &seat, &read.participation.IsOfOwner); err != nil {
			return err
		}
		read.participation.Kind, read.participation.Key, read.participation.Seat = domain.StructureObject(kind), domain.PlanThreadKey(key), domain.SeatKey(seat)
		everyone = append(everyone, read)
		return nil
	}, `
		SELECT tp.id, ct.crew_id, st.owner_user_id, tp.woken_by_all, ct.left_plan_at IS NULL,
		       ct.plan_object, ct.plan_key, COALESCE(held.seat_key, ''),
		       COALESCE(a.user_id, m.owner_user_id, 0) = st.owner_user_id
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN thread_participants tp ON tp.thread_id = ct.thread_id
		JOIN sessions s ON s.id = tp.session_id
		JOIN agents a ON a.id = tp.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN LATERAL (
			SELECT h.seat_key FROM session_lineages l
			JOIN seat_holds h ON h.lineage_id = l.id
			WHERE l.id = s.lineage_id AND l.current_session_id = s.id
			  AND h.crew_id = ct.crew_id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
			LIMIT 1
		) held ON TRUE
		WHERE `+whereSQL+`
		ORDER BY tp.id
	`, scopeID); err != nil {
		return fmt.Errorf("list who the plan of a crew wakes: %w", err)
	}
	plans := crewPlans{querier: querier, crypto: crypto, read: map[int64]domain.StructurePlan{}}
	changed, woken := []int64{}, []int64{}
	for _, read := range everyone {
		plan, err := plans.planOf(ctx, read.ownerUserID, read.crewID)
		if err != nil {
			return err
		}
		isWokenByAll := !read.isPlanned || plan.WakesByAll(read.participation)
		if isWokenByAll == read.isWokenByAll {
			continue
		}
		changed = append(changed, read.participantID)
		if isWokenByAll {
			woken = append(woken, read.participantID)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	if _, err := querier.Exec(ctx, `UPDATE thread_participants SET woken_by_all = id = ANY($2::bigint[]) WHERE id = ANY($1::bigint[])`, changed, woken); err != nil {
		return fmt.Errorf("settle who the plan of a crew wakes: %w", err)
	}
	return nil
}
