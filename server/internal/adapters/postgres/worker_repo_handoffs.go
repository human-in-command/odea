package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var (
	_ workerports.HandoffSweepRepository       = (*WorkerRepo)(nil)
	_ workerports.HandoffActionSweepRepository = (*WorkerRepo)(nil)
)

// Handoff repository: orphan actions, live and abandoned handoffs, pending
// ends and successor inventory.

// --- 10. Sweeper: Orphan Actions ---
func (r *WorkerRepo) ListOpenActions(ctx context.Context) ([]workerports.OrphanAction, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT a.id, a.type, a.state, a.target_session_id, a.target_installation_id,
		       a.origin_thread_id,
		       COALESCE(mi.name, ms.name, ''),
		       a.parameters, a.result, a.content_key_id, `+actionOwnerUserIDSQL("a")+`, a.requested_at
		FROM actions a
		LEFT JOIN installations i ON i.id = a.target_installation_id
		LEFT JOIN machines mi ON mi.id = i.machine_id
		LEFT JOIN sessions s ON s.id = a.target_session_id
		LEFT JOIN agents ag ON ag.id = s.agent_id
		LEFT JOIN machines ms ON ms.id = ag.machine_id
		WHERE a.state IN ('requested', 'in_progress')
		  AND a.type <> $1
		ORDER BY a.requested_at ASC, a.id ASC
	`, domain.ActionTypePermissionWait)
	if err != nil {
		return nil, fmt.Errorf("list open actions: %w", err)
	}
	defer rows.Close()

	var out []workerports.OrphanAction
	for rows.Next() {
		var (
			a           workerports.OrphanAction
			keyID       *string
			ownerUserID int64
		)
		if err := rows.Scan(
			&a.ID, &a.Type, &a.State, &a.TargetSessionID, &a.TargetInstallationID,
			&a.OriginThreadID, &a.MachineName, &a.Parameters, &a.Result, &keyID, &ownerUserID, &a.RequestedAt,
		); err != nil {
			return nil, fmt.Errorf("scan open action: %w", err)
		}
		if a.Parameters, err = r.crypto.openActionJSON(ownerUserID, "parameters", keyID, a.Parameters); err != nil {
			return nil, fmt.Errorf("open action %d parameters: %w", a.ID, err)
		}
		if a.Result, err = r.crypto.openActionJSON(ownerUserID, "result", keyID, a.Result); err != nil {
			return nil, fmt.Errorf("open action %d result: %w", a.ID, err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) FailOrphanAction(ctx context.Context, actionID int64, expectedState string, result []byte, now time.Time) (bool, error) {
	var updated bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q, `a.id = $1 AND a.state = $2`, actionID, expectedState)
		if err != nil || !found {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, result)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET state = 'failed', parameters = $2, result = $3, content_key_id = $4, finished_at = $5
			WHERE id = $1
		`, actionID, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, now); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("fail orphan action %d: %w", actionID, err)
	}
	return updated, nil
}

func (r *WorkerRepo) AbandonHandoffByLaunchAction(ctx context.Context, actionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (int64, bool, error) {
	locked, found, err := abandonHandoffTx(ctx, r.pool, r.crypto,
		`h.action_id = $1 AND h.state = 'launch'`, []any{actionID},
		cause, &reason, now)
	if err != nil {
		return 0, false, fmt.Errorf("abandon handoff by launch action %d: %w", actionID, err)
	}
	if !found {
		return 0, false, nil
	}
	if locked.triggerKind == "auto" {
		if err := r.maybeExcludeAfterRepeatedAbandons(ctx, locked.sessionID, now); err != nil {
			return 0, false, err
		}
	}
	return locked.id, true, nil
}

func (r *WorkerRepo) MarkHandoffEndFailedByAction(ctx context.Context, actionID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE handoffs
		SET end_mode = 'marked'
		WHERE end_action_id = $1 AND end_mode = 'terminated'
	`, actionID)
	if err != nil {
		return fmt.Errorf("mark handoff end failed for action %d: %w", actionID, err)
	}
	return nil
}

// --- 11. Sweeper: Handoffs Expiration & Gentle End ---
func (r *WorkerRepo) ListActiveHandoffs(ctx context.Context) ([]workerports.ActiveHandoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT h.id, h.session_id, h.agent_id, h.state,
		       h.action_id, COALESCE(a.state, ''), a.result, a.content_key_id, `+actionOwnerUserIDSQL("a")+`,
		       (s.ended_at IS NOT NULL) AS session_ended,
		       h.due_at, COALESCE(h.trigger_kind, 'manual'),
		       (h.deposited_at IS NOT NULL) AS note_deposited
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		LEFT JOIN actions a ON a.id = h.action_id
		WHERE h.state IN ('handoff_note', 'launch')
		ORDER BY h.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list active handoffs: %w", err)
	}
	defer rows.Close()

	var out []workerports.ActiveHandoff
	for rows.Next() {
		var (
			h           workerports.ActiveHandoff
			actionKeyID *string
			ownerUserID int64
		)
		if err := rows.Scan(
			&h.ID, &h.SessionID, &h.AgentID, &h.State,
			&h.ActionID, &h.ActionState, &h.ActionResult, &actionKeyID, &ownerUserID,
			&h.SessionEnded, &h.DueAt, &h.TriggerKind, &h.NoteDeposited,
		); err != nil {
			return nil, fmt.Errorf("scan active handoff: %w", err)
		}
		if len(h.ActionResult) > 0 {
			if h.ActionResult, err = r.crypto.openActionJSON(ownerUserID, "result", actionKeyID, h.ActionResult); err != nil {
				return nil, fmt.Errorf("open active handoff %d action result: %w", h.ID, err)
			}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) AbandonHandoff(ctx context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	locked, found, err := abandonHandoffTx(ctx, r.pool, r.crypto,
		`h.id = $1 AND h.state IN ('handoff_note', 'launch')`, []any{handoffID},
		cause, &reason, now)
	if err != nil {
		return false, fmt.Errorf("abandon handoff %d: %w", handoffID, err)
	}
	if !found {
		return false, nil
	}
	if locked.triggerKind == "auto" {
		if err := r.maybeExcludeAfterRepeatedAbandons(ctx, locked.sessionID, now); err != nil {
			return false, err
		}
	}
	return true, nil
}

// SilentlyCancelHandoff transitions a pending handoff_note handoff on an
// already-ended session to abandoned with seen_at set, without running the
// automatic handoff circuit breaker or alerting the operator.
func (r *WorkerRepo) SilentlyCancelHandoff(ctx context.Context, handoffID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	var cancelled bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockHandoffForUpdate(txCtx, q,
			`h.id = $1 AND h.state = 'handoff_note' AND h.successor_session_id IS NULL`, handoffID)
		if err != nil || !found {
			return err
		}
		nextReason := locked.reason
		if nextReason == nil {
			rCopy := reason
			nextReason = &rCopy
		}
		sealed, err := r.crypto.sealHandoffFields(locked.ownerUserID, locked.keyID, locked.handoffNote, nextReason, locked.parameters)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE handoffs
			SET state = 'abandoned',
			    abandoned_at = COALESCE(abandoned_at, $2),
			    seen_at = COALESCE(seen_at, $2),
			    due_at = NULL,
			    handoff_note = $3,
			    reason = $4,
			    parameters = $5,
			    content_key_id = $6,
			    abandon_cause = COALESCE(abandon_cause, $7)
			WHERE id = $1
		`, handoffID, now, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, string(cause)); err != nil {
			return err
		}
		cancelled = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("silently cancel handoff %d: %w", handoffID, err)
	}
	return cancelled, nil
}

func (r *WorkerRepo) maybeExcludeAfterRepeatedAbandons(ctx context.Context, sessionID int64, now time.Time) error {
	return suspendAutoHandoffsAfterAbandon(ctx, QuerierFromContext(ctx, r.pool), sessionID, now, r.crypto)
}

// autoHandoffBreakerLine is the thread line that says automatic handoffs stop.
func autoHandoffBreakerLine(sessionID int64, label string, abandoned int) (string, string, []byte, error) {
	content := domain.HandoffLineAutoSuspended(label, abandoned)
	event, data, err := domain.EncodeEventFields(domain.AutoHandoffSuspendedEvent(sessionID, abandoned))
	return content, event, data, err
}

// suspendAutoHandoffsAfterAbandon applies the automatic handoff circuit
// breaker once a handoff was abandoned: when the session's abandoned
// automatic relays reach the domain threshold, the session receives no
// further automatic handoffs (the guard derives that from the same count),
// each of its open threads is told once, and a visible incident is
// persisted. The persisted incident is the once-only marker: later
// abandonments of an already-suspended session stay silent.
func suspendAutoHandoffsAfterAbandon(ctx context.Context, q Querier, sessionID int64, now time.Time, enc contentCrypto) error {
	s, err := loadAutoBreakerSession(ctx, q, sessionID)
	if err != nil {
		return err
	}
	if !domain.AutoHandoffBreakerTripped(s.abandoned) {
		return nil
	}
	alreadySuspended, err := autoBreakerRecorded(ctx, q, sessionID)
	if err != nil {
		return err
	}
	if alreadySuspended {
		return nil
	}

	label := domain.AutoHandoffBreakerLabel(s.agentName, s.machineName, s.code, s.role)
	if err := tellAutoBreakerThread(ctx, q, sessionID, s.agentID, label, s.abandoned, now, enc); err != nil {
		return err
	}

	var ownerPtr *int64
	if s.ownerUserID > 0 {
		uid := s.ownerUserID
		ownerPtr = &uid
	}
	return recordAutoBreakerIncident(ctx, q, sessionID, domain.BuildAutoHandoffBreakerIncident(
		sessionID,
		ownerPtr,
		s.machineName,
		s.agentName,
		s.code,
		domain.SessionTool(s.adapter, s.agentType),
		label,
		s.abandoned,
		now,
	))
}

// autoBreakerSession is what the circuit breaker reads of a session.
type autoBreakerSession struct {
	abandoned   int
	agentID     int64
	ownerUserID int64
	agentName   string
	agentType   string
	adapter     string
	machineName string
	code        string
	role        *string
}

func loadAutoBreakerSession(ctx context.Context, q Querier, sessionID int64) (autoBreakerSession, error) {
	var s autoBreakerSession
	err := q.QueryRow(ctx, `
		SELECT (SELECT COUNT(*)::int
		        FROM handoffs ha
		        WHERE ha.session_id = s.id
		          AND ha.state = 'abandoned'
		          AND ha.trigger_kind = 'auto'),
		       s.agent_id, m.owner_user_id, ag.name, COALESCE(ag.agent_type, ''),
		       COALESCE(s.adapter, ''), m.name, COALESCE(s.code, ''), s.role
		FROM sessions s
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		WHERE s.id = $1
	`, sessionID).Scan(&s.abandoned, &s.agentID, &s.ownerUserID, &s.agentName, &s.agentType, &s.adapter, &s.machineName, &s.code, &s.role)
	if err != nil {
		return autoBreakerSession{}, fmt.Errorf("load session %d for the auto handoff breaker: %w", sessionID, err)
	}
	return s, nil
}

// autoBreakerRecorded reports whether the once-only incident is already there.
func autoBreakerRecorded(ctx context.Context, q Querier, sessionID int64) (bool, error) {
	var alreadySuspended bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM connector_incidents
		    WHERE kind = $1 AND session_id = $2
		)
	`, domain.IncidentKindAutoHandoffSuspended, sessionID).Scan(&alreadySuspended); err != nil {
		return false, fmt.Errorf("check auto handoff breaker incident for session %d: %w", sessionID, err)
	}
	return alreadySuspended, nil
}

// tellAutoBreakerThread posts the suspension line of the session.
func tellAutoBreakerThread(ctx context.Context, q Querier, sessionID, agentID int64, label string, abandoned int, now time.Time, enc contentCrypto) error {
	content, launchEvent, data, err := autoHandoffBreakerLine(sessionID, label, abandoned)
	if err != nil {
		return err
	}
	threadIDs, err := openThreadIDsOfSession(ctx, q, sessionID)
	if err != nil {
		return err
	}
	// Post the suspension alert only in the origin thread, if it participates
	// and is open.
	originThreadID, err := abandonedAutoHandoffOriginThreadID(ctx, q, sessionID)
	if err != nil {
		return err
	}
	for _, threadID := range domain.HandoffAlertThreads(threadIDs, originThreadID) {
		// The launch_failed event covers the outcome of the failed launches;
		// the event vocabulary is closed by a schema check.
		if _, _, err := insertSystemMessage(ctx, q, threadID, content, launchEvent, data, &agentID, &sessionID, now, enc); err != nil {
			return err
		}
	}
	return nil
}

func recordAutoBreakerIncident(ctx context.Context, q Querier, sessionID int64, inc domain.ConnectorIncident) error {
	if _, err := q.Exec(ctx, `
		INSERT INTO connector_incidents (
			kind, severity, machine, owner_user_id, agent, session_code, tool,
			message, details, occurred_at, created_at, session_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12)
	`,
		inc.Kind,
		inc.Severity,
		inc.Machine,
		inc.OwnerUserID,
		inc.Agent,
		inc.SessionCode,
		inc.Tool,
		inc.Message,
		string(inc.Details),
		inc.OccurredAt,
		inc.CreatedAt,
		inc.SessionID,
	); err != nil {
		return fmt.Errorf("record auto handoff breaker incident for session %d: %w", sessionID, err)
	}
	return nil
}

// openThreadIDsOfSession lists the open threads the session participates in.
func openThreadIDsOfSession(ctx context.Context, q Querier, sessionID int64) ([]int64, error) {
	rows, err := q.Query(ctx, `
		SELECT t.id
		FROM threads t
		JOIN thread_participants tp ON tp.thread_id = t.id
		WHERE tp.session_id = $1
		  AND t.state = 'open'
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list open threads of session %d for the auto handoff breaker: %w", sessionID, err)
	}
	// Drain the cursor before writing: one connection cannot pipeline a
	// reader and a writer.
	var threadIDs []int64
	for rows.Next() {
		var threadID int64
		if err := rows.Scan(&threadID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan open thread of session %d: %w", sessionID, err)
		}
		threadIDs = append(threadIDs, threadID)
	}
	rows.Close()
	return threadIDs, rows.Err()
}

// abandonedAutoHandoffOriginThreadID returns the origin thread of the most
// recent abandoned automatic handoff: its action carries the thread the
// handoff was decided in, 0 when nothing says.
func abandonedAutoHandoffOriginThreadID(ctx context.Context, q Querier, sessionID int64) (int64, error) {
	var originThreadID int64
	err := q.QueryRow(ctx, `
		SELECT COALESCE(a.origin_thread_id, 0)
		FROM handoffs ha
		JOIN actions a ON a.id = ha.action_id
		WHERE ha.session_id = $1
		  AND ha.state = 'abandoned'
		  AND ha.trigger_kind = 'auto'
		ORDER BY ha.id DESC LIMIT 1
	`, sessionID).Scan(&originThreadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("load origin thread of session %d for the auto handoff breaker: %w", sessionID, err)
	}
	return originThreadID, nil
}

const pendingHandoffEndsSQL = `
		SELECT h.id, h.session_id, h.agent_id, a.machine_id,
		       s.adapter, a.agent_type, COALESCE(s.session_key, ''),
		       s.code, s.pid, COALESCE(s.cwd, ''),
		       h.successor_session_id, (s.ended_at IS NOT NULL) AS session_ended,
		       h.wait_ends_at,
		       h.credit_switch,
		       h.requester_kind, h.requester_handle,
		       h.requester_agent_id, h.requester_session_id,
		       s.installation_id,
		       COALESCE(sa.name, ''), COALESCE(sm.name, ''), COALESCE(ss.code, ''), COALESCE(ss.role, ''),
		       EXISTS (
		           SELECT 1
		           FROM actions la
		           LEFT JOIN installations li ON li.id = la.target_installation_id
		           WHERE la.type = $1
		             AND (la.result_session_id IS NULL OR la.result_session_id = s.id)
		             AND (
		                 la.result_session_id = s.id
		                 OR (
		                     length(btrim(COALESCE(s.session_key, ''))) > 0
		                     AND (
		                         btrim(COALESCE(la.result->>'session_key', '')) = btrim(s.session_key)
		                         OR btrim(COALESCE(la.parameters->>'` + apiv3.ParamSessionKey + `', '')) = btrim(s.session_key)
		                     )
		                     AND (
		                         li.machine_id = a.machine_id
		                         OR (la.parameters ? '` + apiv3.ParamMachineID + `' AND (la.parameters->>'` + apiv3.ParamMachineID + `') ~ '^[0-9]+$' AND (la.parameters->>'` + apiv3.ParamMachineID + `')::bigint = a.machine_id)
		                     )
		                 )
		                 OR (
		                     la.target_session_id = s.id
		                     AND la.result_session_id IS NULL
		                 )
		             )
		       ),
		       (SELECT la.origin_thread_id
		        FROM actions la
		        LEFT JOIN installations li ON li.id = la.target_installation_id
		        WHERE la.type = $1
		          AND (la.result_session_id IS NULL OR la.result_session_id = s.id)
		          AND (
		              la.result_session_id = s.id
		              OR (
		                  length(btrim(COALESCE(s.session_key, ''))) > 0
		                  AND (
		                      btrim(COALESCE(la.result->>'session_key', '')) = btrim(s.session_key)
		                      OR btrim(COALESCE(la.parameters->>'` + apiv3.ParamSessionKey + `', '')) = btrim(s.session_key)
		                  )
		                  AND (
		                      li.machine_id = a.machine_id
		                      OR (la.parameters ? '` + apiv3.ParamMachineID + `' AND (la.parameters->>'` + apiv3.ParamMachineID + `') ~ '^[0-9]+$' AND (la.parameters->>'` + apiv3.ParamMachineID + `')::bigint = a.machine_id)
		                  )
		              )
		              OR (
		                  la.target_session_id = s.id
		                  AND la.result_session_id IS NULL
		              )
		          )
		        ORDER BY CASE
		            WHEN la.result_session_id = s.id THEN 0
		            WHEN length(btrim(COALESCE(s.session_key, ''))) > 0 AND (
		                btrim(COALESCE(la.result->>'session_key', '')) = btrim(s.session_key)
		                OR btrim(COALESCE(la.parameters->>'` + apiv3.ParamSessionKey + `', '')) = btrim(s.session_key)
		            ) THEN 1
		            ELSE 2
		        END, la.id DESC
		        LIMIT 1)
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		JOIN agents a ON a.id = h.agent_id
		LEFT JOIN sessions ss ON ss.id = h.successor_session_id
		LEFT JOIN agents sa ON sa.id = ss.agent_id
		LEFT JOIN machines sm ON sm.id = sa.machine_id
		WHERE h.state = 'done'
		  AND h.end_mode IS NULL
		  AND h.wait_ends_at IS NOT NULL
		ORDER BY h.wait_ends_at ASC, h.id ASC
	`

func (r *WorkerRepo) ListPendingHandoffEnds(ctx context.Context) ([]workerports.PendingHandoffEnd, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, pendingHandoffEndsSQL, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list pending handoff ends: %w", err)
	}
	defer rows.Close()

	var out []workerports.PendingHandoffEnd
	for rows.Next() {
		var (
			p                                          workerports.PendingHandoffEnd
			creditSwitch                               bool
			succAgent, succMachine, succCode, succRole string
		)
		if err := rows.Scan(
			&p.ID, &p.SessionID, &p.AgentID, &p.MachineID,
			&p.Adapter, &p.AgentType, &p.SessionKey,
			&p.Code, &p.PID, &p.CWD,
			&p.SuccessorSessionID, &p.SessionEnded, &p.WaitEndsAt,
			&creditSwitch,
			&p.RequesterKind, &p.RequesterHandle,
			&p.RequesterAgentID, &p.RequesterSessionID,
			&p.InstallationID, &succAgent, &succMachine, &succCode, &succRole,
			&p.LaunchedByAgora, &p.OriginThreadID,
		); err != nil {
			return nil, fmt.Errorf("scan pending handoff end: %w", err)
		}
		if p.SuccessorSessionID != nil {
			p.SuccessorLabel = domain.SessionDetail{
				Session:     domain.Session{Code: succCode, Role: succRole},
				AgentName:   succAgent,
				MachineName: succMachine,
			}.DisplayLabel()
		}
		p.ImmediateEnd = domain.HandoffRequiresImmediateEnd("", false, creditSwitch)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) CompletePendingHandoffEnd(ctx context.Context, handoffID int64, endMode string, endActionID *int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE handoffs
		SET end_mode = $1,
		    end_action_id = $2,
		    wait_ends_at = NULL
		WHERE id = $3 AND state = 'done' AND end_mode IS NULL AND wait_ends_at IS NOT NULL
	`, endMode, endActionID, handoffID)
	if err != nil {
		return false, fmt.Errorf("complete pending handoff end %d: %w", handoffID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// BuildSessionThreadInventory delegates to OrchestrationRepo for emergency
// credit-rescue handoff instruction generation.
func (r *WorkerRepo) BuildSessionThreadInventory(ctx context.Context, sessionID, agentID int64, now time.Time) ([]domain.HandoffThreadInventory, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).BuildSessionThreadInventory(ctx, sessionID, agentID, now)
}

// TakesPartInTeamThread delegates to OrchestrationRepo for emergency
// credit-rescue handoff instruction generation.
func (r *WorkerRepo) TakesPartInTeamThread(ctx context.Context, sessionID int64) (bool, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).TakesPartInTeamThread(ctx, sessionID)
}

// ListAliveSpawnedSessions delegates to OrchestrationRepo for emergency
// credit-rescue handoff instruction generation.
func (r *WorkerRepo) ListAliveSpawnedSessions(ctx context.Context, sessionID int64) ([]domain.HandoffLaunchedSession, int, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).ListAliveSpawnedSessions(ctx, sessionID)
}
