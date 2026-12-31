package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.UIPostRecipientRepository = (*MessagingRepo)(nil)
	_ messagingports.UIPostContextRepository   = (*MessagingRepo)(nil)
)

func (r *MessagingRepo) DocumentInThreadExists(ctx context.Context, docID, threadID int64) (bool, error) {
	var exists bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM documents WHERE id = $1 AND thread_id = $2)`, docID, threadID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *MessagingRepo) MessageInThreadExists(ctx context.Context, messageID, threadID int64) (bool, error) {
	var exists bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM messages WHERE id = $1 AND thread_id = $2)`, messageID, threadID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *MessagingRepo) FindThreadParticipantByAgent(ctx context.Context, threadID, agentID int64) (int64, *int64, error) {
	var (
		agent   int64
		session *int64
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT tp.agent_id, tp.session_id
				FROM thread_participants tp
				WHERE tp.thread_id = $1 AND tp.agent_id = $2
				ORDER BY (tp.session_id IS NOT NULL) DESC, tp.id ASC
				LIMIT 1
			`, threadID, agentID).Scan(&agent, &session)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, domain.ErrNotFound
	}
	if err != nil {
		return 0, nil, err
	}
	return agent, session, nil
}

func (r *MessagingRepo) FindThreadParticipantByAvailability(ctx context.Context, threadID, availabilityID, teamID int64) (int64, *int64, error) {
	var (
		agent   int64
		session *int64
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT tp.agent_id, tp.session_id
				FROM availabilities av
				JOIN thread_participants tp ON tp.thread_id = $1 AND tp.agent_id = av.agent_id
				WHERE av.id = $2 AND av.team_id = $3 AND av.revoked_at IS NULL
				ORDER BY (tp.session_id IS NOT NULL) DESC, tp.id ASC
				LIMIT 1
			`, threadID, availabilityID, teamID).Scan(&agent, &session)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, domain.ErrNotFound
	}
	if err != nil {
		return 0, nil, err
	}
	return agent, session, nil
}

func (r *MessagingRepo) FindSessionRecipient(ctx context.Context, code string, viewerUserID int64) (int64, int64, error) {
	var agID, sessID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT relay.agent_id, relay.id
				FROM sessions s
				JOIN agents a ON a.id = s.agent_id
				JOIN machines m ON m.id = a.machine_id
				LEFT JOIN session_lineages l ON l.id = s.lineage_id
				JOIN sessions relay ON relay.id = COALESCE(l.current_session_id, s.id)
				WHERE `+sessionCodeIsSQL("$1")+`
				  AND m.owner_user_id = $2`+sessionByCodeOrderSQL, code, viewerUserID).Scan(&agID, &sessID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("resolve 'for' session: %w", err)
	}
	return agID, sessID, nil
}

func (r *MessagingRepo) FindAgentRecipient(ctx context.Context, agentName, machineName string, viewerUserID int64) (int64, error) {
	var agID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT a.id
				FROM agents a
				JOIN machines m ON m.id = a.machine_id
				WHERE lower(a.name) = lower($1)
				  AND lower(m.name) = lower($2)
				  AND m.retired_at IS NULL
				  AND m.owner_user_id = $3
				ORDER BY a.last_seen_at DESC
				LIMIT 1
			`, agentName, machineName, viewerUserID).Scan(&agID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve 'for' agent: %w", err)
	}
	return agID, nil
}

func (r *MessagingRepo) GetUserDisplayName(ctx context.Context, userID int64) (string, error) {
	var dn string
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT COALESCE(NULLIF(display_name, ''), login) FROM users WHERE id = $1`, userID).Scan(&dn); err != nil {
		return "", err
	}
	return dn, nil
}
