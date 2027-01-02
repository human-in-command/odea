package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

var _ workerports.ThreadEndingRepository = (*WorkerRepo)(nil)

func (r *WorkerRepo) FindThreadEnding(ctx context.Context, threadID int64) (domain.ThreadEnding, bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	origin, found, err := (&CrewRepo{pool: r.pool, crypto: r.crypto}).FindCrewThread(ctx, threadID)
	if err != nil || !found {
		return domain.ThreadEnding{}, false, err
	}
	ending := domain.ThreadEnding{Origin: origin}
	if origin.End.Kind != domain.PlanThreadEndsAfterAnswer {
		return ending, true, nil
	}
	var ownerUserID int64
	if err := querier.QueryRow(ctx, `
		SELECT st.owner_user_id, ct.quiet_told_at IS NOT NULL, t.team_id IS NOT NULL
		FROM crew_threads ct JOIN structures st ON st.id = ct.structure_id JOIN threads t ON t.id = ct.thread_id
		WHERE ct.thread_id = $1
	`, threadID).Scan(&ownerUserID, &ending.IsTold, &ending.IsForOutside); err != nil {
		return ending, false, fmt.Errorf("read whether thread %d was told quiet: %w", threadID, err)
	}
	plan, isWorking, err := readCrewPlan(ctx, querier, r.crypto, ownerUserID, origin.CrewID)
	if err != nil {
		return ending, false, err
	}
	ending.Plan, ending.IsStopped = plan, !isWorking
	if ending.Answers, err = listThreadAnswers(ctx, querier, origin.CrewID, threadID); err != nil {
		return ending, false, err
	}
	ending.Seated, err = listSeatedSessions(ctx, querier, origin.CrewID)
	return ending, err == nil, err
}

func listThreadAnswers(ctx context.Context, querier Querier, crewID, threadID int64) ([]domain.CrewAnswer, error) {
	var answers []domain.CrewAnswer
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var asked domain.CrewMember
		var isPerson, isOfOwner, isAutomatic bool
		var seat string
		if err := rows.Scan(&isPerson, &isOfOwner, &asked.Account, &asked.Lineage, &seat, &isAutomatic); err != nil {
			return err
		}
		asked.Seat, asked.Party = domain.SeatKey(seat), domain.PlanPartyOutside
		switch {
		case seat != "":
			asked.Party = domain.PlanPartySeat
		case isOfOwner && isPerson:
			asked.Party = domain.PlanPartyOwner
		case isOfOwner:
			asked.Party = domain.PlanPartyOwnerAgents
		}
		answers = append(answers, domain.CrewAnswer{Asked: asked, By: asked, IsAutomatic: isAutomatic})
		return nil
	}, `
		WITH answered AS (
			SELECT rs.id, rs.session_id, q.id AS message_id, a.agent_type = 'human' AS is_person,
			       COALESCE(a.user_id, m.owner_user_id, 0) AS account_id,
			       CASE WHEN a.agent_type = 'human'
			            THEN COALESCE(rs.answered_at, CASE WHEN q.answer_mode = 'any' THEN q.answered_at END)
			            WHEN rs.closed_at IS NULL THEN rs.done_at END AS answered_at
			FROM messages q
			JOIN request_statuses rs ON rs.message_id = q.id
			JOIN agents a ON a.id = rs.agent_id
			LEFT JOIN machines m ON m.id = a.machine_id
			WHERE q.thread_id = $2 AND q.kind = 'request' AND q.deleted_at IS NULL AND q.withdrawn_at IS NULL
		)
		SELECT answered.is_person, answered.account_id = st.owner_user_id, answered.account_id, COALESCE(s.lineage_id, 0),
		       COALESCE(held.seat_key, ''),
		       EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = answered.message_id AND aa.status = 'sent')
		FROM answered
		JOIN crews c ON c.id = $1
		JOIN structures st ON st.id = c.structure_id
		LEFT JOIN sessions s ON s.id = answered.session_id
		LEFT JOIN LATERAL (
			SELECT h.seat_key FROM seat_holds h
			WHERE h.crew_id = c.id AND h.lineage_id = s.lineage_id AND h.seat_key IS NOT NULL
			  AND h.started_at <= answered.answered_at AND (h.ended_at IS NULL OR h.ended_at > answered.answered_at)
			ORDER BY h.id DESC LIMIT 1
		) held ON TRUE
		WHERE answered.answered_at IS NOT NULL
		ORDER BY answered.id
	`, crewID, threadID); err != nil {
		return nil, fmt.Errorf("list the answers given in thread %d: %w", threadID, err)
	}
	return answers, nil
}

func (r *WorkerRepo) MarkQuietThreadTold(ctx context.Context, threadID int64, now time.Time) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crew_threads SET quiet_told_at = $2 WHERE thread_id = $1 AND quiet_told_at IS NULL
	`, threadID, now)
	if err != nil {
		return false, fmt.Errorf("mark thread %d told quiet: %w", threadID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *WorkerRepo) TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalCurrentRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, line, now)
}
