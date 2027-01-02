package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (r *SessionRepo) AcceptPendingInvitations(ctx context.Context, agentID, sessionID int64, heldThreadIDs []int64, now time.Time) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	if err := holdThreads(ctx, q, `id IN (SELECT waiting.thread_id FROM pending_invitations waiting WHERE waiting.agent_id = $1 AND waiting.state = 'pending')`, agentID); err != nil {
		return 0, err
	}
	rows, err := q.Query(ctx, `
		SELECT pi.id, pi.thread_id, t.owner_user_id, t.team_id,
		       pi.invited_by, pi.invited_by_kind, pi.invited_by_label,
		       pi.include_history, `+invitedReadsFromSQL+`, pi.created_at
		FROM pending_invitations pi
		JOIN threads t ON t.id = pi.thread_id
		JOIN agents a ON a.id = pi.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE pi.agent_id = $1
		  AND pi.state = 'pending'
		  AND pi.expires_at > $2
		  AND t.state = 'open'
		  AND NOT `+stoppedByLinkSQL+`
		  AND pi.thread_id <> ALL(COALESCE($3::bigint[], '{}'))
		ORDER BY pi.id ASC
	`, agentID, now, heldThreadIDs)
	if err != nil {
		return 0, fmt.Errorf("list pending invitations for agent %d: %w", agentID, err)
	}
	var pending []pendingInviteRow
	for rows.Next() {
		var p pendingInviteRow
		if err := rows.Scan(
			&p.id, &p.threadID, &p.ownerUserID, &p.teamID,
			&p.invitedBy, &p.invitedByKind, &p.invitedByLabel,
			&p.includeHistory, &p.readsFrom, &p.createdAt,
		); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan pending invitation: %w", err)
		}
		pending = append(pending, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, nil
	}

	sess, err := r.GetSessionByID(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	inviteRef := sess.Handle() + "#" + sess.Code

	accepted := 0
	for _, p := range pending {
		tag, err := q.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, added_by, reads_from)
			VALUES ($1, $2, $3, 'member', `+enteredAtSQL("$4", "$1")+`, $5, $6)
			ON CONFLICT DO NOTHING
		`, p.threadID, agentID, sessionID, now, p.invitedBy, p.readsFrom)
		if err != nil {
			return accepted, fmt.Errorf("add participant from pending invitation %d: %w", p.id, err)
		}
		if tag.RowsAffected() > 0 {
			if err := seedSessionThreadReceiptFromCommittedMax(ctx, q, sessionID, p.threadID, now); err != nil {
				return accepted, fmt.Errorf("seed receipt from pending invitation %d: %w", p.id, err)
			}
		}

		sysMsgID, err := r.insertPendingInvitationAcceptedMessage(ctx, q, p, inviteRef, agentID, sessionID, now)
		if err != nil {
			return accepted, err
		}

		if _, err := q.Exec(ctx, `
			UPDATE pending_invitations
			SET state = 'accepted', resolved_at = $2, session_id = $3, message_id = $4
			WHERE id = $1
		`, p.id, now, sessionID, sysMsgID); err != nil {
			return accepted, fmt.Errorf("mark pending invitation %d accepted: %w", p.id, err)
		}
		if _, err := q.Exec(ctx, `
			UPDATE threads
			SET last_message_id = $2, last_activity_at = GREATEST(last_activity_at, $3)
			WHERE id = $1
		`, p.threadID, sysMsgID, now); err != nil {
			return accepted, fmt.Errorf("update thread %d activity on pending invitation: %w", p.threadID, err)
		}
		accepted++
	}
	return accepted, settleSessionWakes(ctx, q, r.crypto, sessionID)
}

func (r *SessionRepo) CloseSession(ctx context.Context, sessionID int64, reason apiv3.SessionEndReason, now time.Time) (domain.SessionDetail, error) {
	if !reason.IsWritten() {
		return domain.SessionDetail{}, fmt.Errorf("close session %d: invalid end reason %q", sessionID, reason)
	}
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE sessions
		SET ended_at = COALESCE(ended_at, $2),
		    end_reason = COALESCE(end_reason, $3),
		    last_seen_at = $2
		WHERE id = $1
	`, sessionID, now, string(reason))
	if err != nil {
		return domain.SessionDetail{}, fmt.Errorf("close session %d: %w", sessionID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	if _, err := q.Exec(ctx, `DELETE FROM session_deliverers WHERE session_id = $1`, sessionID); err != nil {
		return domain.SessionDetail{}, fmt.Errorf("clear session %d deliverers: %w", sessionID, err)
	}
	if _, err := q.Exec(ctx, `DELETE FROM turn_waits WHERE session_id = $1`, sessionID); err != nil {
		return domain.SessionDetail{}, fmt.Errorf("clear session %d turn waits: %w", sessionID, err)
	}
	if err := expirePendingEntryRequestsForSession(ctx, q, sessionID, now); err != nil {
		return domain.SessionDetail{}, err
	}
	if domain.HandoffSurvivesSessionEnd(reason) {
		if _, err := silentlyCancelUndepositedHandoffNotesTx(ctx, r.pool, r.crypto, sessionID, domain.HandoffAbandonCause("session_ended"), "session ended", now); err != nil {
			return domain.SessionDetail{}, fmt.Errorf("abandon undeposited handoff_note handoffs for session %d: %w", sessionID, err)
		}
	} else {
		if _, err := silentlyCancelPendingHandoffNotesTx(ctx, r.pool, r.crypto, sessionID, domain.HandoffAbandonCause("session_ended"), "session ended", now); err != nil {
			return domain.SessionDetail{}, fmt.Errorf("abandon handoff_note handoffs for session %d: %w", sessionID, err)
		}
	}
	if err := freeEndedSeats(ctx, &CrewRepo{pool: r.pool, crypto: r.crypto}, now, sessionID); err != nil {
		return domain.SessionDetail{}, err
	}
	if err := r.cleanupEndedSessionThreads(ctx, sessionID, reason, now); err != nil {
		return domain.SessionDetail{}, err
	}
	return r.GetSessionByID(ctx, sessionID)
}

func (r *SessionRepo) FindOpenTerminateAction(ctx context.Context, sessionID int64) (*domain.Action, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		SELECT `+actionSelectColumns("")+`
		FROM actions
		WHERE type = $2
		  AND state IN ('requested', 'in_progress')
		  AND (
		      target_session_id = $1
		      OR (parameters ? '`+apiv3.ParamSessionID+`' AND (parameters->>'`+apiv3.ParamSessionID+`') ~ '^[0-9]+$' AND (parameters->>'`+apiv3.ParamSessionID+`')::bigint = $1)
		  )
		ORDER BY id DESC
		LIMIT 1
	`, sessionID, domain.ActionTypeSessionTerminate))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("find open terminate action for session %d: %w", sessionID, err)
	}
	return &out, nil
}

func (r *SessionRepo) ReplaceHibernatedEndReason(ctx context.Context, sessionID int64, reason apiv3.SessionEndReason) error {
	if !reason.IsWritten() {
		return fmt.Errorf("replace hibernated end reason for session %d: invalid end reason %q", sessionID, reason)
	}
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE sessions
		SET end_reason = $2
		WHERE id = $1 AND end_reason = $3
	`, sessionID, string(reason), string(apiv3.SessionEndHibernated)); err != nil {
		return fmt.Errorf("replace hibernated end reason for session %d: %w", sessionID, err)
	}
	return nil
}

func (r *SessionRepo) cleanupEndedSessionThreads(ctx context.Context, sessionID int64, endReason apiv3.SessionEndReason, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	hibernated, err := hasHibernatedHandoff(ctx, q, sessionID)
	if err != nil {
		return err
	}
	beingReplaced, err := isRefusedReliefBeingReplaced(ctx, q, sessionID)
	if err != nil {
		return err
	}
	waitingHandoff := false
	if domain.HandoffSurvivesSessionEnd(endReason) {
		waitingHandoff, err = hasSurvivingDepositedHandoff(ctx, q, sessionID)
		if err != nil {
			return err
		}
	}
	if hibernated || beingReplaced || waitingHandoff {
		return nil
	}
	sess, err := r.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if err := closeEndedSessionRequests(ctx, q, sessionID, sess.AgentID, endReason, now); err != nil {
		return err
	}
	sessLabel := endedSessionLabel(sess)
	lineageID, handedOver, err := readEndedSessionSuccession(ctx, q, sessionID)
	if err != nil {
		return err
	}
	threads, err := listEndedSessionThreads(ctx, q, r.crypto, sessionID)
	if err != nil {
		return err
	}
	for _, th := range threads {
		if err := cleanupEndedSessionThread(ctx, q, th, sess, sessLabel, sessionID, lineageID, handedOver, endReason, now, r.crypto); err != nil {
			return err
		}
	}
	return nil
}

func cleanupEndedSessionThread(ctx context.Context, q Querier, th endedSessionThreadRow, sess domain.SessionDetail, sessLabel string, sessionID, lineageID int64, handedOver bool, endReason apiv3.SessionEndReason, now time.Time, enc contentCrypto) error {
	remaining, err := listRemainingThreadParticipants(ctx, q, th.id, sessionID)
	if err != nil {
		return err
	}
	outcome := domain.DecideEndedSessionThreadDeparture(domain.EndedSessionThreadContext{
		SessionID:      sessionID,
		AgentID:        sess.AgentID,
		LineageID:      lineageID,
		HandedOver:     handedOver,
		CreatedBy:      th.createdBy,
		CreatedSession: th.createdSession,
		MandateSession: th.mandateSession,
		Remaining:      toSessionThreadPresences(remaining),
	})
	switch outcome.Action {
	case domain.SessionDepartureSkip:
		return nil
	case domain.SessionDepartureSilentSuperseded:
		return finishSupersededSessionDeparture(ctx, q, th.id, sessionID, remaining, outcome, now)
	}
	successorLabel := ""
	if outcome.CoversCreator {
		successorLabel, err = transferEndedSessionCreator(ctx, q, th, remaining)
		if err != nil {
			return err
		}
	}
	if outcome.CoversMandate {
		if err := liftEndedSessionMandate(ctx, q, th.id); err != nil {
			return err
		}
	}
	if err := removeEndedSessionParticipant(ctx, q, th.id, sessionID, now); err != nil {
		return err
	}
	if th.state != domain.ThreadStateOpen {
		return nil
	}
	if err := emitSessionRemovedMessage(ctx, q, th, sessLabel, endReason, successorLabel, outcome.CoversMandate, now, enc); err != nil {
		return err
	}
	return notifySoleRemainingParticipant(ctx, q, enc, th, remaining, now)
}

type endedSessionThreadRow struct {
	id             int64
	subject        string
	state          string
	ownerUserID    *int64
	teamID         *int64
	createdBy      int64
	createdSession *int64
	mandateHolder  *int64
	mandateSession *int64
}

type endedSessionParticipantRow struct {
	id              int64
	agentID         int64
	sessionID       *int64
	agentName       string
	agentType       string
	machineName     string
	sessionCode     string
	sessionRole     string
	sessionEndedAt  *time.Time
	lineageID       int64
	sessionActive   bool
	directSuccessor bool
}

func hasHibernatedHandoff(ctx context.Context, q Querier, sessionID int64) (bool, error) {
	var hibernated bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM handoffs
			WHERE session_id = $1 AND state = 'hibernated'
		)
	`, sessionID).Scan(&hibernated); err != nil {
		return false, fmt.Errorf("check hibernated handoff for session %d: %w", sessionID, err)
	}
	return hibernated, nil
}

func endedSessionLabel(sess domain.SessionDetail) string {
	if strings.TrimSpace(sess.Role) != "" {
		return sess.Handle() + "#" + strings.TrimSpace(sess.Role)
	}
	return sess.Handle() + "#" + sess.Code
}

func listEndedSessionThreads(ctx context.Context, q Querier, crypto contentCrypto, sessionID int64) ([]endedSessionThreadRow, error) {
	tRows, err := q.Query(ctx, `
		SELECT t.id, t.subject, t.content_key_id, t.state, t.owner_user_id, t.team_id,
		       COALESCE(t.created_by, 0), t.created_session, t.mandate_holder, t.mandate_session
		FROM threads t
		WHERE t.state <> 'archived'
		  AND EXISTS (
		      SELECT 1 FROM thread_participants tp
		      WHERE tp.thread_id = t.id AND tp.session_id = $1
		  )
		ORDER BY t.id ASC
		FOR UPDATE
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list threads for ended session %d: %w", sessionID, err)
	}
	var threads []endedSessionThreadRow
	for tRows.Next() {
		var (
			tr    endedSessionThreadRow
			keyID *string
		)
		if err := tRows.Scan(
			&tr.id, &tr.subject, &keyID, &tr.state, &tr.ownerUserID, &tr.teamID,
			&tr.createdBy, &tr.createdSession, &tr.mandateHolder, &tr.mandateSession,
		); err != nil {
			tRows.Close()
			return nil, fmt.Errorf("scan thread for ended session %d: %w", sessionID, err)
		}
		if tr.subject, err = crypto.readThreadText(tr.id, "subject", keyID, tr.subject); err != nil {
			tRows.Close()
			return nil, fmt.Errorf("open thread %d subject: %w", tr.id, err)
		}
		threads = append(threads, tr)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, err
	}
	return threads, nil
}

func listRemainingThreadParticipants(ctx context.Context, q Querier, threadID, endedSessionID int64) ([]endedSessionParticipantRow, error) {
	pRows, err := q.Query(ctx, `
		SELECT tp.id, tp.agent_id, tp.session_id,
		       a.name, a.agent_type, m.name,
		       COALESCE(s.code, ''), COALESCE(s.role, ''), s.ended_at,
		       COALESCE(s.lineage_id, 0),
		       s.id IS NOT NULL AND (
		           s.ended_at IS NULL
		           OR EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state IN ('hibernated', 'launch'))
		       ),
		       s.id IS NOT NULL AND EXISTS (
		           SELECT 1 FROM handoffs h
		           WHERE h.session_id = $2
		             AND h.state = 'done'
		             AND h.successor_session_id = s.id
		       )
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = tp.session_id
		WHERE tp.thread_id = $1
		ORDER BY tp.joined_at ASC, tp.id ASC
	`, threadID, endedSessionID)
	if err != nil {
		return nil, fmt.Errorf("list participants for thread %d during session close: %w", threadID, err)
	}
	var remaining []endedSessionParticipantRow
	for pRows.Next() {
		var pr endedSessionParticipantRow
		if err := pRows.Scan(
			&pr.id, &pr.agentID, &pr.sessionID,
			&pr.agentName, &pr.agentType, &pr.machineName,
			&pr.sessionCode, &pr.sessionRole, &pr.sessionEndedAt,
			&pr.lineageID, &pr.sessionActive, &pr.directSuccessor,
		); err != nil {
			pRows.Close()
			return nil, fmt.Errorf("scan participant for thread %d during session close: %w", threadID, err)
		}
		if pr.sessionID != nil && *pr.sessionID == endedSessionID {
			continue
		}
		remaining = append(remaining, pr)
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return nil, err
	}
	return remaining, nil
}

func transferEndedSessionCreator(ctx context.Context, q Querier, th endedSessionThreadRow, remaining []endedSessionParticipantRow) (string, error) {
	return transferEndedSessionCreatorTo(ctx, q, th.id, remaining[0])
}

func endedSessionSuccessorLabel(succ endedSessionParticipantRow) string {
	if domain.IsHumanAgentType(succ.agentType) {
		return domain.FormatHumanHandle(succ.agentName)
	}
	label := succ.agentName + "@" + succ.machineName
	if strings.TrimSpace(succ.sessionRole) != "" {
		label += "#" + strings.TrimSpace(succ.sessionRole)
	} else if succ.sessionCode != "" {
		label += "#" + succ.sessionCode
	}
	return label
}

func liftEndedSessionMandate(ctx context.Context, q Querier, threadID int64) error {
	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET mandate_mode = 'floating',
		    mandate_holder = NULL,
		    mandate_since = NULL,
		    mandate_session = NULL
		WHERE id = $1
	`, threadID); err != nil {
		return fmt.Errorf("lift mandate on thread %d: %w", threadID, err)
	}
	return nil
}

func removeEndedSessionParticipant(ctx context.Context, querier Querier, threadID, sessionID int64, now time.Time) error {
	if _, err := querier.Exec(ctx, `
		WITH gone AS (
			DELETE FROM thread_participants
			WHERE thread_id = $1 AND session_id = $2
			RETURNING session_id, thread_id, reads_from, woken_by_all
		)`+noteLeftQuietSQL("$3::timestamptz"), threadID, sessionID, now); err != nil {
		return fmt.Errorf("remove session %d from thread %d: %w", sessionID, threadID, err)
	}
	return nil
}

// The text carries no parenthesised code: the screen translates event_data.end_reason.
func formatSessionRemovedMessage(sessLabel string, endReason apiv3.SessionEndReason, successorLabel string, coversMandate bool) (string, domain.RemovedEvent) {
	line := fmt.Sprintf("%s left the thread: session ended", sessLabel)
	if successorLabel != "" {
		line += fmt.Sprintf("; creator role passes to %s", successorLabel)
	}
	if coversMandate {
		line += "; held the mandate, which is lifted"
	}
	return line, domain.RemovedEvent{
		Actor:         domain.SystemEventActor(),
		Cause:         domain.RemoveCauseSessionEnded,
		Creator:       successorLabel,
		EndReason:     domain.SessionEndReason(endReason),
		MandateLifted: coversMandate,
		Removed:       sessLabel,
	}
}

func emitSessionRemovedMessage(ctx context.Context, q Querier, th endedSessionThreadRow, sessLabel string, endReason apiv3.SessionEndReason, successorLabel string, coversMandate bool, now time.Time, enc contentCrypto) error {
	line, removed := formatSessionRemovedMessage(sessLabel, endReason, successorLabel, coversMandate)
	event, evRaw, err := domain.EncodeEventFields(removed)
	if err != nil {
		return fmt.Errorf("encode removed message on thread %d: %w", th.id, err)
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, event, evRaw)
	sealedContent, sealedEventData, contentKeyID, err := enc.sealSystemMessage(th.id, line, evRaw, false)
	if err != nil {
		return err
	}
	var sysMsgID int64
	if err := q.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			content, event, event_data, created_at, silent, content_key_id
		)
		VALUES ($1, $2, $3, 'system', $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, th.id, th.ownerUserID, th.teamID, sealedContent, event, sealedEventData, now, silent, contentKeyID).Scan(&sysMsgID); err != nil {
		return fmt.Errorf("emit removed message on thread %d: %w", th.id, err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET last_message_id = $2, last_activity_at = GREATEST(last_activity_at, $3)
		WHERE id = $1
	`, th.id, sysMsgID, now); err != nil {
		return fmt.Errorf("update thread %d activity on session close: %w", th.id, err)
	}
	return nil
}

func notifySoleRemainingParticipant(ctx context.Context, querier Querier, crypto contentCrypto, th endedSessionThreadRow, remaining []endedSessionParticipantRow, now time.Time) error {
	soleParts := make([]domain.SoleThreadParticipant, 0, len(remaining))
	for _, rem := range remaining {
		soleParts = append(soleParts, domain.SoleThreadParticipant{
			AgentID:        rem.agentID,
			AgentType:      rem.agentType,
			SessionID:      rem.sessionID,
			SessionEndedAt: rem.sessionEndedAt,
		})
	}
	sole := domain.RemainingAloneParticipant(soleParts)
	if sole == nil {
		return nil
	}
	storedLine, keyID, err := crypto.sealBreadcrumbLine(ctx, querier, sole.AgentID, &th.id, domain.SoleThreadLine(th.id, th.subject))
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `INSERT INTO breadcrumbs (to_agent, to_session, thread_id, kind, line, created_at, content_key_id) VALUES ($1, $2, $3, 'signal', $4, $5, $6)`,
		sole.AgentID, sole.SessionID, th.id, storedLine, now, keyID); err != nil {
		return fmt.Errorf("insert sole-thread breadcrumb on thread %d: %w", th.id, err)
	}
	return nil
}

func expirePendingEntryRequestsForSession(ctx context.Context, q Querier, sessionID int64, now time.Time) error {
	if _, err := q.Exec(ctx, `
		UPDATE entry_requests
		SET state = CASE WHEN state = 'pending' THEN 'expired' ELSE state END,
		    resolved_at = COALESCE(resolved_at, $2)
		WHERE session_id = $1
		  AND resolved_at IS NULL
	`, sessionID, now); err != nil {
		return fmt.Errorf("resolve entry requests for session %d: %w", sessionID, err)
	}
	return nil
}

func expirePendingEntryRequestsForMachine(ctx context.Context, q Querier, machineID int64, now time.Time) error {
	if _, err := q.Exec(ctx, `
		UPDATE entry_requests
		SET state = CASE WHEN state = 'pending' THEN 'expired' ELSE state END,
		    resolved_at = COALESCE(resolved_at, $2)
		WHERE resolved_at IS NULL
		  AND session_id IN (
		      SELECT s.id
		      FROM sessions s
		      JOIN agents a ON a.id = s.agent_id
		      WHERE a.machine_id = $1 AND s.ended_at IS NOT NULL
		  )
	`, machineID, now); err != nil {
		return fmt.Errorf("resolve entry requests for machine %d: %w", machineID, err)
	}
	return nil
}
