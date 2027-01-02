package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var (
	_ structuresports.StandingThreadRepository      = (*CrewRepo)(nil)
	_ structuresports.StandingThreadEntryRepository = (*CrewRepo)(nil)
)

func (r *CrewRepo) ListStandingThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	return r.listCrewThreads(ctx, `ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL`, crewID)
}

func (r *CrewRepo) ListOpenTemplateThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	return r.listCrewThreads(ctx, `ct.crew_id = $1 AND ct.plan_object = 'template' AND t.state = 'open'`, crewID)
}

func (r *CrewRepo) OpenStandingThread(ctx context.Context, origin domain.CrewThreadOrigin, thread domain.Thread, withOwner bool) (int64, error) {
	messaging := &MessagingRepo{pool: r.pool, crypto: r.crypto}
	opened, err := messaging.CreateThread(ctx, thread)
	if err != nil {
		return 0, fmt.Errorf("open the standing thread %s of crew %d: %w", origin.Key, origin.CrewID, err)
	}
	origin.ThreadID = opened.ID
	if err := r.RecordCrewThread(ctx, origin); err != nil {
		return 0, err
	}
	if withOwner && thread.OwnerUserID != nil {
		if _, _, err := r.enterOwner(ctx, messaging, opened.ID, *thread.OwnerUserID, thread.CreatedAt); err != nil {
			return 0, err
		}
	}
	event, eventData, err := domain.EncodeEventFields(domain.OpenedEvent{Actor: domain.SystemEventActor()})
	if err != nil {
		return 0, fmt.Errorf("encode the opening of thread %d: %w", opened.ID, err)
	}
	line, err := messaging.CreateMessage(ctx, domain.Message{
		ThreadID: opened.ID, OwnerUserID: thread.OwnerUserID, Kind: domain.MessageKindSystem,
		Content: "Thread opened: " + thread.Subject, Event: event, EventData: eventData, CreatedAt: thread.CreatedAt,
	})
	if err != nil {
		return 0, err
	}
	return opened.ID, messaging.UpdateThreadLastActivity(ctx, opened.ID, &line.ID, thread.CreatedAt)
}

func (r *CrewRepo) enterOwner(ctx context.Context, messaging *MessagingRepo, threadID, ownerUserID int64, now time.Time) (string, bool, error) {
	owner, err := (&AuthRepo{pool: r.pool}).GetUserByID(ctx, ownerUserID)
	if err != nil {
		return "", false, err
	}
	human, err := messaging.EnsureHumanAgent(ctx, owner, now)
	if err != nil {
		return "", false, err
	}
	_, isNew, err := messaging.AddParticipant(ctx, domain.ThreadParticipant{
		ThreadID: threadID, AgentID: human.ID, Role: string(domain.ParticipantRoleMember), JoinedAt: now,
	})
	return domain.FormatHumanHandle(human.Name), isNew, err
}

func (r *CrewRepo) EnterOwner(ctx context.Context, threadID, ownerUserID int64, now time.Time) error {
	owner, isNew, err := r.enterOwner(ctx, &MessagingRepo{pool: r.pool, crypto: r.crypto}, threadID, ownerUserID, now)
	if err != nil || !isNew {
		return err
	}
	event, eventData, err := domain.EncodeEventFields(domain.JoinedEvent{Actor: domain.SystemEventActor(), Cause: domain.JoinCauseLaunch, Participant: owner})
	if err != nil {
		return fmt.Errorf("encode the entry of the owner in thread %d: %w", threadID, err)
	}
	_, err = insertLaunchSystemMessage(ctx, QuerierFromContext(ctx, r.pool), r.crypto, threadID, &ownerUserID, nil, "joined: "+owner, &event, event, eventData, now)
	return err
}

func (r *CrewRepo) LeaveStandingThreads(ctx context.Context, threadIDs []int64, now time.Time) error {
	if len(threadIDs) == 0 {
		return nil
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crew_threads SET left_plan_at = $2, reserved_to_owner = FALSE
		WHERE thread_id = ANY($1::bigint[]) AND plan_object = 'thread' AND left_plan_at IS NULL
	`, threadIDs, now); err != nil {
		return fmt.Errorf("leave the standing threads %v: %w", threadIDs, err)
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM crew_thread_readers approved USING crew_threads ct, crews c
		WHERE approved.thread_id = ANY($1::bigint[]) AND ct.thread_id = approved.thread_id AND c.id = ct.crew_id
		  AND (ct.linked_at IS NULL OR c.removed_at IS NOT NULL)
	`, threadIDs); err != nil {
		return fmt.Errorf("end the approvals of threads %v: %w", threadIDs, err)
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `DELETE FROM crew_thread_pins WHERE thread_id = ANY($1::bigint[])`, threadIDs); err != nil {
		return fmt.Errorf("unpin the documents of threads %v: %w", threadIDs, err)
	}
	return nil
}

func (r *CrewRepo) ReserveThreadsToOwner(ctx context.Context, crewID int64, keys []domain.PlanThreadKey, now time.Time) error {
	var reserved []int64
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var threadID int64
		var isReserved bool
		if err := rows.Scan(&threadID, &isReserved); err != nil {
			return err
		}
		if isReserved {
			reserved = append(reserved, threadID)
		}
		return nil
	}, `
		UPDATE crew_threads SET reserved_to_owner = plan_key = ANY($2::text[])
		WHERE crew_id = $1 AND plan_object = 'thread' AND left_plan_at IS NULL
		  AND reserved_to_owner <> (plan_key = ANY($2::text[]))
		RETURNING thread_id, reserved_to_owner
	`, crewID, textKeys(keys)); err != nil {
		return fmt.Errorf("reserve the threads of the owner in crew %d: %w", crewID, err)
	}
	for _, threadID := range reserved {
		if err := r.sendOutsideAway(ctx, threadID, now); err != nil {
			return err
		}
	}
	return nil
}

func (r *CrewRepo) EnterStandingThread(ctx context.Context, threadID int64, seat domain.SeatKey, sessionIDs []int64, now time.Time) error {
	for _, sessionID := range sessionIDs {
		if err := enterStandingThreads(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, seat, []int64{threadID}, now); err != nil {
			return err
		}
	}
	return nil
}

func (r *CrewRepo) PinThreadDocuments(ctx context.Context, threadID int64, pins []domain.CrewPin, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	keys := make([]string, 0, len(pins))
	for _, pin := range pins {
		keys = append(keys, string(pin.Key))
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM crew_thread_pins WHERE thread_id = $1 AND document_key <> ALL($2::text[])
	`, threadID, keys); err != nil {
		return fmt.Errorf("unpin the documents of thread %d: %w", threadID, err)
	}
	for _, pin := range pins {
		if _, err := querier.Exec(ctx, `
			INSERT INTO crew_thread_pins (thread_id, document_key, document_id, structure_id, version_number, pinned_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (thread_id, document_key) DO UPDATE
			SET document_id = EXCLUDED.document_id, structure_id = EXCLUDED.structure_id,
			    version_number = EXCLUDED.version_number, pinned_at = EXCLUDED.pinned_at
			WHERE crew_thread_pins.document_id <> EXCLUDED.document_id
		`, threadID, string(pin.Key), pin.DocumentID, pin.StructureID, pin.Version, now); err != nil {
			return fmt.Errorf("pin document %d in thread %d: %w", pin.DocumentID, threadID, err)
		}
	}
	return nil
}

func textKeys[Key ~string](keys []Key) []string {
	texts := make([]string, 0, len(keys))
	for _, key := range keys {
		texts = append(texts, string(key))
	}
	return texts
}
