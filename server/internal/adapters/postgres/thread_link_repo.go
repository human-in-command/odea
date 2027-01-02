package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.ThreadLinkRepository = (*CrewRepo)(nil)

func (r *CrewRepo) LockThreadToLink(ctx context.Context, ownerUserID, threadID int64) error {
	var locked int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT id FROM threads WHERE id = $1 AND owner_user_id = $2 FOR UPDATE
	`, threadID, ownerUserID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock thread %d: %w", threadID, err)
	}
	return nil
}

func (r *CrewRepo) FindThreadToLink(ctx context.Context, ownerUserID, threadID int64) (domain.ThreadToLink, error) {
	var found domain.ThreadToLink
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM crew_threads ct WHERE ct.thread_id = t.id), (
			SELECT count(*) FROM pending_invitations waiting
			JOIN agents a ON a.id = waiting.agent_id LEFT JOIN machines m ON m.id = a.machine_id
			WHERE waiting.thread_id = t.id AND waiting.state = 'pending' AND waiting.expires_at > now()
			  AND `+outsideAgentSQL("a", "m", "$2::bigint")+`
		) + (
			SELECT count(*) FROM gateways g
			WHERE g.thread_id = t.id AND g.last_seen_at IS NULL AND g.revoked_at IS NULL AND g.expires_at > now()
		)
		FROM threads t
		WHERE t.id = $1 AND t.owner_user_id = $2
	`, threadID, ownerUserID).Scan(&found.HasCrew, &found.Invitations)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ThreadToLink{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.ThreadToLink{}, fmt.Errorf("read what links thread %d: %w", threadID, err)
	}
	found.Thread, err = (&MessagingRepo{pool: r.pool, crypto: r.crypto}).GetThread(ctx, threadID)
	return found, err
}

func (r *CrewRepo) ListThreadLinkPeople(ctx context.Context, crewID, threadID int64) ([]domain.ThreadLinkPerson, error) {
	people := []domain.ThreadLinkPerson{}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var person domain.ThreadLinkPerson
		var seat string
		actor := &person.Actor
		if err := rows.Scan(&person.ParticipantID, &person.Handle, &actor.Asked.Agent, &actor.Asked.Session, &actor.Account,
			&actor.IsPerson, &actor.IsGuest, &actor.Lineage, &seat, &person.ReadsFrom); err != nil {
			return err
		}
		actor.Session, actor.Hold = actor.Asked.Session, domain.SeatHold{CrewID: crewID, Seat: domain.SeatKey(seat)}
		if actor.IsPerson {
			person.Handle = domain.FormatHumanHandle(person.Handle)
		}
		people = append(people, person)
		return nil
	}, `
		WITH seated AS (
			SELECT l.current_session_id AS session_id, h.seat_key
			FROM seat_holds h JOIN session_lineages l ON l.id = h.lineage_id
			WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		), person AS (
			SELECT p.id, p.agent_id, p.session_id, p.reads_from FROM thread_participants p WHERE p.thread_id = $2
			UNION ALL
			SELECT 0, s.agent_id, s.id, 0 FROM seated JOIN sessions s ON s.id = seated.session_id AND s.ended_at IS NULL
			WHERE NOT EXISTS (SELECT 1 FROM thread_participants p WHERE p.thread_id = $2 AND p.session_id = s.id)
		)
		SELECT person.id,
		       CASE WHEN a.agent_type IN ('human', 'guest') THEN a.name ELSE a.name || COALESCE('@' || m.name, '') || COALESCE('#' || s.code, '') END,
		       a.id, COALESCE(s.id, 0), COALESCE(a.user_id, m.owner_user_id, 0), a.agent_type = 'human', a.agent_type = 'guest',
		       COALESCE(s.lineage_id, -s.id, 0), COALESCE(seated.seat_key, ''), person.reads_from
		FROM person
		JOIN agents a ON a.id = person.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = person.session_id
		LEFT JOIN seated ON seated.session_id = person.session_id
		WHERE a.agent_type <> 'guest' OR NOT EXISTS (
			SELECT 1 FROM gateways g WHERE g.thread_id = $2 AND g.agent_id = a.id AND g.last_seen_at IS NULL
		)
		ORDER BY person.id, a.id, s.id
	`, crewID, threadID); err != nil {
		return nil, fmt.Errorf("list who thread %d and crew %d gather: %w", threadID, crewID, err)
	}
	return people, nil
}

func (r *CrewRepo) FindReplacedThread(ctx context.Context, threadID int64) (domain.ReplacedThread, error) {
	thread, err := (&MessagingRepo{pool: r.pool, crypto: r.crypto}).GetThread(ctx, threadID)
	if err != nil {
		return domain.ReplacedThread{}, err
	}
	replaced := domain.ReplacedThread{ID: thread.ID, Subject: thread.Subject}
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT t.state = 'open' AND ct.linked_at IS NULL AND NOT EXISTS (
			SELECT 1 FROM messages m WHERE m.thread_id = t.id AND m.kind <> 'system'
		)
		FROM threads t JOIN crew_threads ct ON ct.thread_id = t.id
		WHERE t.id = $1
	`, threadID).Scan(&replaced.Closes); err != nil {
		return domain.ReplacedThread{}, fmt.Errorf("read whether somebody wrote in thread %d: %w", threadID, err)
	}
	return replaced, nil
}

func (r *CrewRepo) LinkThread(ctx context.Context, link domain.ThreadLink, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	if link.Replaced != nil {
		if err := r.replaceStandingThread(ctx, *link.Replaced, now); err != nil {
			return err
		}
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, reserved_to_owner, linked_at)
		VALUES ($1, $2, $3, $4, 'thread', $5, $6, $7)
	`, link.ThreadID, link.CrewID, link.StructureID, link.Version, string(link.Key), link.IsReservedToOwner, now); err != nil {
		return fmt.Errorf("link thread %d to crew %d: %w", link.ThreadID, link.CrewID, err)
	}
	for _, reader := range link.Readers {
		if _, err := querier.Exec(ctx, `
			INSERT INTO crew_thread_readers (thread_id, party, seat_key) VALUES ($1, $2, $3)
		`, link.ThreadID, string(reader.Party), string(reader.Seat)); err != nil {
			return fmt.Errorf("record who reads the past of thread %d: %w", link.ThreadID, err)
		}
	}
	if _, err := querier.Exec(ctx, `UPDATE threads SET access = 'invitation' WHERE id = $1`, link.ThreadID); err != nil {
		return fmt.Errorf("close the free entry of thread %d: %w", link.ThreadID, err)
	}
	return openPastToApprovedSeats(ctx, querier, `ct.thread_id = $1`, link.ThreadID)
}

func (r *CrewRepo) replaceStandingThread(ctx context.Context, replaced domain.ReplacedThread, now time.Time) error {
	if err := r.LeaveStandingThreads(ctx, []int64{replaced.ID}, now); err != nil {
		return err
	}
	if err := r.PinThreadDocuments(ctx, replaced.ID, nil, now); err != nil {
		return err
	}
	if err := settleCrewWakes(ctx, QuerierFromContext(ctx, r.pool), r.crypto, `ct.thread_id = $1`, replaced.ID); err != nil {
		return err
	}
	if !replaced.Closes {
		return nil
	}
	var ownerUserID *int64
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		UPDATE threads SET state = 'closed', closed_at = $2, closed_by = NULL, closed_reason = NULL
		WHERE id = $1 RETURNING owner_user_id
	`, replaced.ID, now).Scan(&ownerUserID); err != nil {
		return fmt.Errorf("close thread %d: %w", replaced.ID, err)
	}
	messaging := &MessagingRepo{pool: r.pool, crypto: r.crypto}
	if err := messaging.RevokeThreadAgentGrants(ctx, replaced.ID, ownerUserID, now); err != nil {
		return err
	}
	if err := messaging.CancelPendingAgentInvitesForThread(ctx, replaced.ID, now); err != nil {
		return err
	}
	if _, err := messaging.StopActiveWakeupsForThread(ctx, replaced.ID, "thread_closed", now); err != nil {
		return err
	}
	event, eventData, err := domain.EncodeEventFields(domain.ClosedEvent{Actor: domain.SystemEventActor()})
	if err != nil {
		return fmt.Errorf("encode the closing of thread %d: %w", replaced.ID, err)
	}
	_, err = insertLaunchSystemMessage(ctx, QuerierFromContext(ctx, r.pool), r.crypto, replaced.ID, ownerUserID, nil,
		"Thread closed: another thread takes its place.", &event, event, eventData, now)
	return err
}

func (r *CrewRepo) KeepDetachedReaders(ctx context.Context, crewID, structureID int64, seats []domain.SeatKey) error {
	keys := make([]string, 0, len(seats))
	for _, seat := range seats {
		keys = append(keys, string(seat))
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM crew_thread_readers approved USING crew_threads ct
		WHERE ct.crew_id = $1 AND ct.thread_id = approved.thread_id AND ct.linked_at IS NOT NULL AND ct.left_plan_at IS NOT NULL
		  AND (ct.structure_id <> $2 OR (approved.party = 'seat' AND NOT approved.seat_key = ANY($3::text[])))
	`, crewID, structureID, keys); err != nil {
		return fmt.Errorf("end the approvals of the threads crew %d left: %w", crewID, err)
	}
	return nil
}

func (r *CrewRepo) KeepThreadReaders(ctx context.Context, threadID int64, readers []domain.ThreadReader) error {
	parties, seats := make([]string, 0, len(readers)), make([]string, 0, len(readers))
	for _, reader := range readers {
		parties, seats = append(parties, string(reader.Party)), append(seats, string(reader.Seat))
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM crew_thread_readers approved WHERE approved.thread_id = $1 AND NOT EXISTS (
			SELECT 1 FROM unnest($2::text[], $3::text[]) AS kept (party, seat_key)
			WHERE kept.party = approved.party AND kept.seat_key = approved.seat_key
		)
	`, threadID, parties, seats); err != nil {
		return fmt.Errorf("end the approvals the plan of thread %d no longer has: %w", threadID, err)
	}
	return nil
}
