package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *WorkerRepo) EnterForRequest(ctx context.Context, threadID, sessionID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	var agentID, ownerUserID, teamID, before int64
	var address string
	err := querier.QueryRow(ctx, `
		SELECT s.agent_id, st.owner_user_id, t.team_id, a.name || '@' || m.name || '#' || s.code, asked.request_id - 1
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		JOIN structures st ON st.id = ct.structure_id
		JOIN sessions s ON s.id = $2 AND s.ended_at IS NULL
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id AND m.owner_user_id = st.owner_user_id
		JOIN LATERAL (
			SELECT min(q.id) AS request_id
			FROM messages q
			JOIN request_statuses rs ON rs.message_id = q.id
			JOIN agents recipient ON recipient.id = rs.agent_id AND recipient.agent_type <> 'human'
			JOIN machines recipient_machine ON recipient_machine.id = recipient.machine_id AND recipient_machine.owner_user_id = st.owner_user_id
			WHERE q.thread_id = t.id AND q.kind = 'request' AND q.deleted_at IS NULL AND q.withdrawn_at IS NULL
			  AND `+openRequestRowSQL("q", "rs")+`
		) asked ON asked.request_id IS NOT NULL
		WHERE ct.thread_id = $1 AND t.team_id IS NOT NULL AND t.state = 'open'
		  AND NOT EXISTS (SELECT 1 FROM thread_participants already WHERE already.thread_id = t.id AND already.session_id = s.id)
	`, threadID, sessionID).Scan(&agentID, &ownerUserID, &teamID, &address, &before)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the request that session %d takes up in thread %d: %w", sessionID, threadID, err)
	}
	messages := &MessagingRepo{pool: r.pool, crypto: r.crypto}
	if err := messages.GrantThreadAgent(ctx, threadID, agentID, ownerUserID, now); err != nil {
		return err
	}
	if _, _, err := messages.AddParticipant(ctx, domain.ThreadParticipant{
		ThreadID: threadID, AgentID: agentID, SessionID: &sessionID, Role: string(domain.ParticipantRoleMember), JoinedAt: now, ReadsFrom: before,
	}); err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO thread_receipts (session_id, thread_id, received_upto, received_at, mode) VALUES ($1, $2, $3, $4, 'push')
	`+upsertThreadReceiptConflictSQL, sessionID, threadID, before, now); err != nil {
		return fmt.Errorf("seed the receipt of session %d in thread %d: %w", sessionID, threadID, err)
	}
	event, eventData, err := domain.EncodeEventFields(domain.JoinedEvent{
		Actor: domain.SystemEventActor(), Cause: domain.JoinCauseLaunch, Participant: address, SessionID: sessionID,
	})
	if err != nil {
		return fmt.Errorf("encode the entry of session %d in thread %d: %w", sessionID, threadID, err)
	}
	_, err = insertLaunchSystemMessage(ctx, querier, r.crypto, threadID, nil, &teamID, "joined: "+address, &event, event, eventData, now)
	return err
}
