package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.CrewTemplateRepository = (*CrewRepo)(nil)

func (r *CrewRepo) FindSeatedOpener(ctx context.Context, sessionID int64) (domain.SeatedOpener, bool, error) {
	opener := domain.SeatedOpener{SessionID: sessionID}
	var crewID int64
	var seat string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT h.crew_id, st.owner_user_id, h.seat_key
		FROM sessions s
		JOIN session_lineages l ON l.id = s.lineage_id AND l.current_session_id = s.id
		JOIN seat_holds h ON h.lineage_id = l.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		WHERE s.id = $1 AND s.ended_at IS NULL
	`, sessionID).Scan(&crewID, &opener.OwnerUserID, &seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return opener, false, nil
	}
	if err != nil {
		return opener, false, fmt.Errorf("read the seat of session %d: %w", sessionID, err)
	}
	opener.Seat = domain.SeatKey(seat)
	opener, err = r.lockSeatedCrew(ctx, opener, crewID)
	return opener, err == nil, err
}

func (r *CrewRepo) lockSeatedCrew(ctx context.Context, opener domain.SeatedOpener, crewID int64) (domain.SeatedOpener, error) {
	crew, err := r.LockCrew(ctx, opener.OwnerUserID, crewID)
	if err != nil {
		return opener, err
	}
	opener.Crew, opener.Documents = crew.Crew, crew.Documents
	versions := &StructureRepo{pool: r.pool, crypto: r.crypto}
	if opener.Version, err = versions.GetStructureVersion(ctx, opener.OwnerUserID, crew.StructureID, crew.Version); err != nil {
		return opener, err
	}
	opener.Seated, err = listSeatedSessions(ctx, QuerierFromContext(ctx, r.pool), crewID)
	return opener, err
}

func listSeatedSessions(ctx context.Context, querier Querier, crewID int64) (map[domain.SeatKey][]domain.SeatedSession, error) {
	seated := map[domain.SeatKey][]domain.SeatedSession{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		var session domain.SeatedSession
		if err := rows.Scan(&seat, &session.SessionID, &session.AgentID, &session.Address, &session.IsAway, &session.IsStopping, &session.Since, &session.OpenRequests); err != nil {
			return err
		}
		seated[domain.SeatKey(seat)] = append(seated[domain.SeatKey(seat)], session)
		return nil
	}, `
		SELECT h.seat_key, s.id, s.agent_id, a.name || '@' || m.name || '#' || s.code,
		       (s.ended_at IS NOT NULL OR EXISTS (
		           SELECT 1 FROM handoffs away WHERE away.session_id = s.id AND away.state IN ('hibernated', 'launch')
		       )),
		       (h.stops_since IS NOT NULL OR EXISTS (
		           SELECT 1 FROM actions act
		           WHERE act.target_session_id = s.id AND act.type = $2 AND act.state IN ('requested', 'in_progress')
		       )),
		       (SELECT min(earliest.started_at) FROM sessions earliest WHERE earliest.lineage_id = l.id), (
			SELECT count(*) FROM request_statuses rs JOIN messages q ON q.id = rs.message_id
			JOIN threads asked ON asked.id = q.thread_id AND asked.state = 'open' AND asked.archived_at IS NULL
			WHERE rs.session_id = s.id AND q.kind = 'request' AND q.deleted_at IS NULL AND q.withdrawn_at IS NULL
			  AND `+openRequestRowSQL("q", "rs")+`
		)
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions s ON s.id = l.current_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		  AND (s.ended_at IS NULL OR EXISTS (SELECT 1 FROM handoffs o WHERE o.session_id = s.id AND o.state IN ('hibernated', 'launch')))
		ORDER BY h.started_at, h.id
	`, crewID, domain.ActionTypeSessionTerminate); err != nil {
		return nil, fmt.Errorf("list who works in the seats of crew %d: %w", crewID, err)
	}
	return seated, nil
}

func (r *CrewRepo) RecordCrewWakeup(ctx context.Context, wakeupID int64, origin domain.StructureOrigin) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, wakeupID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), origin.Key, origin.Constraint); err != nil {
		return fmt.Errorf("record the origin of wake-up %d: %w", wakeupID, err)
	}
	return nil
}

func (r *CrewRepo) EnterOwnerAtOpening(ctx context.Context, threadID, ownerUserID int64, now time.Time) error {
	_, _, err := r.enterOwner(ctx, &MessagingRepo{pool: r.pool, crypto: r.crypto}, threadID, ownerUserID, now)
	return err
}
