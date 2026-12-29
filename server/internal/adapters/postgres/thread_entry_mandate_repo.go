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

var (
	_ messagingports.ThreadEntryRepository         = (*MessagingRepo)(nil)
	_ messagingports.ThreadEntryRequestsRepository = (*MessagingRepo)(nil)
	_ messagingports.ThreadMandateRepository       = (*MessagingRepo)(nil)
)

// GetThreadEntryMeta returns thread metadata needed to evaluate a join request.
func (r *MessagingRepo) GetThreadEntryMeta(ctx context.Context, threadID int64) (messagingports.ThreadEntryMeta, error) {
	q := QuerierFromContext(ctx, r.pool)
	var meta messagingports.ThreadEntryMeta
	err := q.QueryRow(ctx, `
		SELECT state, access, scope, owner_user_id, team_id, created_by, created_session
		FROM threads
		WHERE id = $1
	`, threadID).Scan(
		&meta.State,
		&meta.Access,
		&meta.Scope,
		&meta.OwnerUserID,
		&meta.TeamID,
		&meta.CreatedBy,
		&meta.CreatedSessionID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.ThreadEntryMeta{}, domain.ErrNotFound
		}
		return messagingports.ThreadEntryMeta{}, fmt.Errorf("load thread %d for join request: %w", threadID, err)
	}
	return meta, nil
}

// IsNonGuestTeamMember reports whether userID belongs to teamID with a non-guest role.
func (r *MessagingRepo) IsNonGuestTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	return isNonGuestTeamMember(ctx, QuerierFromContext(ctx, r.pool), teamID, userID)
}

// IsNonGuestTeamMember reports whether userID belongs to teamID with a non-guest role.
func (r *ContentRepo) IsNonGuestTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	return isNonGuestTeamMember(ctx, QuerierFromContext(ctx, r.pool), teamID, userID)
}

func isNonGuestTeamMember(ctx context.Context, q Querier, teamID, userID int64) (bool, error) {
	var isMember bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM team_members tm
			JOIN teams team ON team.id = tm.team_id
			LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			WHERE tm.team_id = $1
			  AND tm.user_id = $2
			  AND COALESCE(mb.role, 'member') <> 'guest'
		)
	`, teamID, userID).Scan(&isMember)
	if err != nil {
		return false, fmt.Errorf("check non-guest team %d member %d: %w", teamID, userID, err)
	}
	return isMember, nil
}

// IsSessionThreadParticipant reports whether agentID/sessionID is already a participant in threadID.
func (r *MessagingRepo) IsSessionThreadParticipant(ctx context.Context, threadID, agentID, sessionID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var already bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM thread_participants
			WHERE thread_id = $1 AND agent_id = $2
			  AND (session_id IS NULL OR session_id = $3)
		)
	`, threadID, agentID, sessionID).Scan(&already)
	if err != nil {
		return false, fmt.Errorf("check participant in thread %d: %w", threadID, err)
	}
	return already, nil
}

// CountRecentEntryRequests counts entry requests submitted by sessionID for threadID since the given time.
func (r *MessagingRepo) CountRecentEntryRequests(ctx context.Context, threadID, sessionID int64, since time.Time) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var recentCount int
	err := q.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM entry_requests
		WHERE thread_id = $1 AND session_id = $2 AND created_at > $3
		  AND state NOT IN ('rejected', 'dismissed')
	`, threadID, sessionID, since).Scan(&recentCount)
	if err != nil {
		return 0, fmt.Errorf("count recent entry requests for thread %d: %w", threadID, err)
	}
	return recentCount, nil
}

// CreateEntryRequest inserts a new entry request and returns its generated ID.
func (r *MessagingRepo) CreateEntryRequest(ctx context.Context, threadID, agentID, sessionID int64, reason string, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	sealed, err := r.crypto.sealEntryRequestFields(nil, threadID, reason, nil)
	if err != nil {
		return 0, fmt.Errorf("insert entry_request: %w", err)
	}
	var reqID int64
	err = q.QueryRow(ctx, `
		INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, created_at, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, threadID, agentID, sessionID, sealed.reason, now, sealed.keyID).Scan(&reqID)
	if err != nil {
		return 0, fmt.Errorf("insert entry_request: %w", err)
	}
	return reqID, nil
}

// GetAgentIdentityByID returns the agent name, machine name, and agent type for agentID.
func (r *MessagingRepo) GetAgentIdentityByID(ctx context.Context, agentID int64) (messagingports.ThreadCreatorInfo, error) {
	q := QuerierFromContext(ctx, r.pool)
	var info messagingports.ThreadCreatorInfo
	err := q.QueryRow(ctx, `
		SELECT a.name, m.name, a.agent_type
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE a.id = $1
	`, agentID).Scan(&info.AgentName, &info.MachineName, &info.AgentType)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.ThreadCreatorInfo{}, domain.ErrNotFound
		}
		return messagingports.ThreadCreatorInfo{}, fmt.Errorf("get agent %d identity: %w", agentID, err)
	}
	return info, nil
}

// IsSessionOpen reports whether sessionID exists and has not ended.
func (r *MessagingRepo) IsSessionOpen(ctx context.Context, sessionID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ended *time.Time
	err := q.QueryRow(ctx, `SELECT ended_at FROM sessions WHERE id = $1`, sessionID).Scan(&ended)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check session %d open: %w", sessionID, err)
	}
	return ended == nil, nil
}

// InsertSignalBreadcrumb inserts a 'signal' breadcrumb targeting toAgent (and optionally toSession).
func (r *MessagingRepo) InsertSignalBreadcrumb(ctx context.Context, toAgent, threadID int64, line string, fromAgent *int64, now time.Time, toSession *int64) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, toAgent, &threadID, line)
	if err != nil {
		return 0, err
	}
	var id int64
	if err := querier.QueryRow(ctx, `
		INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, from_agent, created_at, to_session, content_key_id)
		VALUES ($1, $2, 'signal', $3, $4, $5, $6, $7)
		RETURNING id
	`, toAgent, threadID, storedLine, fromAgent, now, toSession, keyID).Scan(&id); err != nil {
		return 0, fmt.Errorf("insert signal breadcrumb for thread %d: %w", threadID, err)
	}
	return id, nil
}

// ListPendingEntryRequests lists pending entry requests for threadID in FIFO order.
func (r *MessagingRepo) ListPendingEntryRequests(ctx context.Context, threadID int64) ([]messagingports.PendingEntryRequestRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT er.id, er.agent_id, er.session_id, a.name, m.name, s.code, COALESCE(s.role, '')
		FROM entry_requests er
		JOIN agents a ON a.id = er.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN sessions s ON s.id = er.session_id
		WHERE er.thread_id = $1
		  AND er.resolved_at IS NULL
		ORDER BY er.created_at ASC, er.id ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list entry requests for thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var pending []messagingports.PendingEntryRequestRow
	for rows.Next() {
		var pr messagingports.PendingEntryRequestRow
		if err := rows.Scan(&pr.ID, &pr.AgentID, &pr.SessionID, &pr.AgentName, &pr.MachineName, &pr.SessionCode, &pr.SessionRole); err != nil {
			return nil, fmt.Errorf("scan entry request for thread %d: %w", threadID, err)
		}
		pending = append(pending, pr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entry requests for thread %d: %w", threadID, err)
	}
	return pending, nil
}

// RejectPendingEntryRequest marks a pending entry request as rejected instead
// of deleting it so For You history retains its outcome (matching DismissJoinRequest).
func (r *MessagingRepo) RejectPendingEntryRequest(ctx context.Context, requestID int64, decidedByUserID *int64, note *string) (bool, error) {
	var updated bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var (
			threadID     int64
			storedReason string
			keyID        *string
		)
		if err := q.QueryRow(txCtx, `
			SELECT thread_id, reason, content_key_id
			FROM entry_requests
			WHERE id = $1 AND resolved_at IS NULL
			FOR UPDATE
		`, requestID).Scan(&threadID, &storedReason, &keyID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		plainReason, err := r.crypto.readContentText(domain.ThreadContentScope("entry_requests", "reason", threadID), keyID, storedReason)
		if err != nil {
			return fmt.Errorf("open entry_requests.reason: %w", err)
		}
		sealed, err := r.crypto.sealEntryRequestFields(keyID, threadID, plainReason, note)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE entry_requests
			SET state = 'rejected',
			    resolved_at = now(),
			    decided_by = COALESCE($2, decided_by),
			    reason = $3,
			    decision_note = $4,
			    content_key_id = $5
			WHERE id = $1
		`, requestID, decidedByUserID, sealed.reason, sealed.decisionNote, sealed.keyID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("reject entry_request %d: %w", requestID, err)
	}
	return updated, nil
}

// DismissPendingEntryRequest settles a pending join request as dismissed.
func (r *MessagingRepo) DismissPendingEntryRequest(ctx context.Context, requestID, decidedByUserID int64) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE entry_requests
		SET state = 'dismissed',
		    resolved_at = now(),
		    decided_by = $2
		WHERE id = $1 AND resolved_at IS NULL
	`, requestID, decidedByUserID)
	if err != nil {
		return false, fmt.Errorf("dismiss join request %d: %w", requestID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// TakeThreadMandateTx locks the thread, verifies eligibility via checkAllowed,
// transfers the mandate, and records the system message and decision atomically.
func (r *MessagingRepo) TakeThreadMandateTx(
	ctx context.Context,
	p messagingports.TakeThreadMandateTxParams,
	checkAllowed func(messagingports.ThreadMandateLockRow) error,
) (int64, error) {
	var sysMsgID int64
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var row messagingports.ThreadMandateLockRow
		err := q.QueryRow(txCtx, `
			SELECT state, owner_user_id, team_id, mandate_mode, mandate_holder, mandate_session
			FROM threads
			WHERE id = $1
			FOR UPDATE
		`, p.ThreadID).Scan(&row.State, &row.OwnerUserID, &row.TeamID, &row.MandateMode, &row.PrevHolder, &row.PrevSession)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("lock thread %d for mandate: %w", p.ThreadID, err)
		}

		if err := q.QueryRow(txCtx, `
			SELECT EXISTS(
				SELECT 1
				FROM thread_participants
				WHERE thread_id = $1 AND agent_id = $2
				  AND (session_id IS NULL OR session_id = $3)
			)
		`, p.ThreadID, p.ActorAgentID, p.ActorSessionID).Scan(&row.IsParticipant); err != nil {
			return fmt.Errorf("check participant for mandate on thread %d: %w", p.ThreadID, err)
		}

		if err := checkAllowed(row); err != nil {
			return err
		}

		sysMsgID, err = r.applyThreadMandateWrites(txCtx, q, p, row)
		return err
	})
	if err != nil {
		return 0, err
	}
	return sysMsgID, nil
}

func (r *MessagingRepo) applyThreadMandateWrites(
	ctx context.Context,
	querier Querier,
	params messagingports.TakeThreadMandateTxParams,
	row messagingports.ThreadMandateLockRow,
) (int64, error) {
	if _, err := querier.Exec(ctx, `
		UPDATE threads
		SET mandate_holder = $1,
		    mandate_session = $2,
		    mandate_since = $3,
		    last_activity_at = $3
		WHERE id = $4
	`, params.ActorAgentID, params.ActorSessionID, params.Now, params.ThreadID); err != nil {
		return 0, fmt.Errorf("update thread %d mandate: %w", params.ThreadID, err)
	}

	storedLine, transferKeyID, err := r.crypto.sealContentText(domain.ThreadContentScope("mandate_transfers", "line", params.ThreadID), params.Line)
	if err != nil {
		return 0, fmt.Errorf("seal mandate transfer for thread %d: %w", params.ThreadID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO mandate_transfers (thread_id, from_agent, to_agent, human_spoke_at, line, session_id, at, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, params.ThreadID, row.PrevHolder, params.ActorAgentID, params.SpokeAt, storedLine, params.ActorSessionID, params.Now, transferKeyID); err != nil {
		return 0, fmt.Errorf("insert mandate transfer for thread %d: %w", params.ThreadID, err)
	}

	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventMandate), params.EventDataJSON)
	sealedContent, sealedEventData, contentKeyID, err := r.crypto.sealSystemMessage(params.ThreadID, params.SysText, params.EventDataJSON, false)
	if err != nil {
		return 0, err
	}
	var sysMsgID int64
	if err := querier.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			caused_by_agent, caused_by_session,
			content, event, event_data, created_at, silent, content_key_id
		)
		VALUES ($1, $2, $3, 'system', $4, $5, $6, 'mandate', $7, $8, $9, $10)
		RETURNING id
	`, params.ThreadID, row.OwnerUserID, row.TeamID, params.ActorAgentID, params.ActorSessionID, sealedContent, sealedEventData, params.Now, silent, contentKeyID).Scan(&sysMsgID); err != nil {
		return 0, fmt.Errorf("insert mandate system message for thread %d: %w", params.ThreadID, err)
	}

	if _, err := querier.Exec(ctx, `
		UPDATE threads SET last_message_id = $2, last_activity_at = $3 WHERE id = $1
	`, params.ThreadID, sysMsgID, params.Now); err != nil {
		return 0, fmt.Errorf("update thread %d last_message_id: %w", params.ThreadID, err)
	}

	sealedDecision, err := r.crypto.sealDecisionFields(params.ThreadID, row.OwnerUserID, row.TeamID, params.DecisionText)
	if err != nil {
		return 0, err
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO decisions (thread_id, kind, text, said_by_human, author_agent, session_id, message_id, created_at, content_key_id, search_marks)
		VALUES ($1, 'mandate', $2, FALSE, $3, $4, $5, $6, $7, $8)
	`, params.ThreadID, sealedDecision.text, params.ActorAgentID, params.ActorSessionID, sysMsgID, params.Now, sealedDecision.keyID, sealedDecision.searchMarks); err != nil {
		return 0, fmt.Errorf("insert mandate decision for thread %d: %w", params.ThreadID, err)
	}

	return sysMsgID, nil
}
