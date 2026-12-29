package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var (
	_ workerports.ActionRepository               = (*WorkerRepo)(nil)
	_ workerports.CreditFailoverReadRepository   = (*WorkerRepo)(nil)
	_ workerports.CreditOwnerConfigRepository    = (*WorkerRepo)(nil)
	_ workerports.CreditArbitrationRepository    = (*WorkerRepo)(nil)
	_ workerports.CreditRescueRepository         = (*WorkerRepo)(nil)
	_ workerports.CreditHandoffContextRepository = (*WorkerRepo)(nil)
)

// Credit anti-cascade repository: tool accounts, quotas, arbitration inputs,
// held messages, rescue handoffs and worker actions.

// --- 4. Credit Failover ---
func (r *WorkerRepo) ListToolAccountOwners(ctx context.Context) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `SELECT DISTINCT owner_user_id FROM tool_accounts WHERE ended_at IS NULL ORDER BY owner_user_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list tool account owners: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return nil, fmt.Errorf("scan owner id: %w", err)
		}
		out = append(out, uid)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) GetOwnerAutoSwitchOnUnavailable(ctx context.Context, ownerUserID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var enabled bool
	err := q.QueryRow(ctx, `SELECT auto_switch_on_unavailable FROM users WHERE id = $1`, ownerUserID).Scan(&enabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("get auto_switch_on_unavailable for user %d: %w", ownerUserID, err)
	}
	return enabled, nil
}

func (r *WorkerRepo) GetOwnerWakeupsPaused(ctx context.Context, ownerUserID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var paused bool
	err := q.QueryRow(ctx, `SELECT wakeups_paused FROM users WHERE id = $1`, ownerUserID).Scan(&paused)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DefaultWakeupsPaused, nil
		}
		return false, fmt.Errorf("get wakeups_paused for user %d: %w", ownerUserID, err)
	}
	return paused, nil
}

func (r *WorkerRepo) ListOwnerToolAccounts(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT ta.id, ta.owner_user_id, ta.provider, ta.label, ta.type,
		       ta.billing_tier, COALESCE(ta.billing_tier_override, ''), ta.billing_tier_override_at,
		       COALESCE(ta.preferred_tool, ''),
		       COALESCE(ta.prompt_cache_ttl, ''),
		       tool_account_capabilities(ta.id, ta.capabilities), ta.key, ta.created_at,
		       COALESCE(tac.state = 'confirmed', FALSE) AS manual_only,
		       COALESCE(tas.state = 'confirmed', FALSE) AS suspended,
		       COALESCE(tas.state = 'excluded', FALSE) AS resumed,
		       CASE WHEN tas.state = 'confirmed' AND tas.switches_sessions THEN tas.decided_at END,
		       CASE tazdr.state WHEN 'confirmed' THEN 'yes' WHEN 'excluded' THEN 'no' ELSE '' END,
		       COALESCE(tasup.state = 'confirmed', FALSE) AS supervised,
		       COALESCE(taap.state, '') AS auto_pick_state
		FROM tool_accounts ta
		LEFT JOIN tool_account_choices tac
		       ON tac.tool_account_id = ta.id AND tac.kind = 'manual_only'
		LEFT JOIN tool_account_choices tas
		       ON tas.tool_account_id = ta.id AND tas.kind = 'suspended'
		LEFT JOIN tool_account_choices tazdr
		       ON tazdr.tool_account_id = ta.id AND tazdr.kind = 'zdr'
		LEFT JOIN tool_account_choices tasup
		       ON tasup.tool_account_id = ta.id AND tasup.kind = 'supervised'
		LEFT JOIN tool_account_choices taap
		       ON taap.tool_account_id = ta.id AND taap.kind = 'auto_pick'
		WHERE ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ORDER BY ta.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list owner tool accounts: %w", err)
	}
	defer rows.Close()
	var out []domain.ToolAccount
	for rows.Next() {
		var (
			a                   domain.ToolAccount
			billingTier         domain.BillingTier
			billingTierOverride domain.BillingTier
			autoPickState       string
		)
		if err := rows.Scan(
			&a.ID, &a.OwnerUserID, &a.Provider, &a.Label, &a.Type,
			&billingTier, &billingTierOverride, &a.BillingTierOverrideAt, &a.PreferredTool, &a.PromptCacheTTL,
			&a.Capabilities, &a.Key, &a.CreatedAt, &a.ManualOnly, &a.Suspended, &a.Resumed,
			&a.SwitchesSessionsSince, &a.ZDR, &a.Supervised, &autoPickState,
		); err != nil {
			return nil, fmt.Errorf("scan tool account: %w", err)
		}
		a.BillingTier = domain.NormalizeBillingTier(billingTier, a.Type)
		a.BillingTierOverride = domain.BillingTier(strings.ToLower(strings.TrimSpace(string(billingTierOverride))))
		a.AutoPick = domain.EffectiveAutoPick(autoPickState, domain.EffectiveAccountBillingTier(a))
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) ListOwnerQuotas(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error) {
	return NewOrchestrationRepo(r.pool).ListQuotasByOwner(ctx, ownerUserID)
}

func (r *WorkerRepo) ListOwnerInstallations(ctx context.Context, ownerUserID int64) ([]domain.Installation, error) {
	return NewOrchestrationRepo(r.pool).ListInstallationsByOwner(ctx, ownerUserID)
}

func (r *WorkerRepo) ListOpenSessionsForArbitration(ctx context.Context, ownerUserID int64) ([]domain.ArbitrationSession, error) {
	return NewOrchestrationRepo(r.pool).ListOpenSessionsForArbitration(ctx, ownerUserID)
}

func (r *WorkerRepo) ListProviderLastLaunches(ctx context.Context, ownerUserID int64) ([]domain.ProviderLastLaunch, error) {
	return NewOrchestrationRepo(r.pool).ListProviderLastLaunches(ctx, ownerUserID)
}

func (r *WorkerRepo) ListUserLevelOverrides(ctx context.Context, ownerUserID int64) ([]domain.UserLevelOverride, error) {
	return NewOrchestrationRepo(r.pool).ListUserLevelOverrides(ctx, ownerUserID)
}

func (r *WorkerRepo) ListUserLevelModelChoices(ctx context.Context, ownerUserID int64) ([]domain.LevelModelChoice, error) {
	return NewOrchestrationRepo(r.pool).ListUserLevelModelChoices(ctx, ownerUserID)
}

// ListRecentProviderLaunchOutcomes returns finished launch actions for an owner
// since a timestamp so the domain can detect providers suffering repeated launch
// failures. Emergency-switch launches are excluded so they cannot feed back into
// the repeated-failure trigger or the relay circuit breaker (#342).
func (r *WorkerRepo) ListRecentProviderLaunchOutcomes(
	ctx context.Context,
	ownerUserID int64,
	since time.Time,
) ([]domain.ProviderLaunchOutcome, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT COALESCE(NULLIF(lower(ta.provider), ''), ''),
		       COALESCE(a.target_tool_account_id, 0),
		       COALESCE(i.tool, ''),
		       COALESCE(a.parameters->>'`+apiv3.ParamTool+`', ''),
		       a.state,
		       a.result,
		       a.content_key_id,
		       `+actionOwnerUserIDSQL("a")+`,
		       COALESCE(a.finished_at, a.requested_at)
		FROM actions a
		LEFT JOIN installations i ON i.id = a.target_installation_id
		LEFT JOIN machines m ON m.id = i.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = COALESCE(a.target_tool_account_id, `+installationPrimaryAccountIDSQL+`)
		WHERE a.type = $3
		  AND a.state IN ('done', 'failed')
		  AND COALESCE(a.finished_at, a.requested_at) >= $2
		  AND COALESCE(a.parameters->>'`+apiv3.ParamCreditSwitch+`', '') <> 'true'
		  AND (
		      (m.owner_user_id = $1 AND m.retired_at IS NULL)
		      OR ta.owner_user_id = $1
		  )
		ORDER BY COALESCE(a.finished_at, a.requested_at) DESC, a.id DESC
	`, ownerUserID, since, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list recent provider launch outcomes for user %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	var out []domain.ProviderLaunchOutcome
	for rows.Next() {
		var (
			provider      string
			accountID     int64
			instTool      string
			paramTool     string
			state         string
			result        []byte
			keyID         *string
			actionOwnerID int64
			finishedAt    time.Time
		)
		if err := rows.Scan(&provider, &accountID, &instTool, &paramTool, &state, &result, &keyID, &actionOwnerID, &finishedAt); err != nil {
			return nil, fmt.Errorf("scan provider launch outcome: %w", err)
		}
		if result, err = r.crypto.openActionJSON(actionOwnerID, "result", keyID, result); err != nil {
			return nil, fmt.Errorf("open provider launch outcome result: %w", err)
		}
		if provider == "" {
			provider = domain.ToolProvider(instTool)
		}
		if provider == "" {
			provider = domain.ToolProvider(paramTool)
		}
		if provider == "" {
			continue
		}
		succeeded := state == domain.ActionStateDone && !domain.LaunchCompletedWithoutSession(state, result)
		out = append(out, domain.ProviderLaunchOutcome{
			Provider:   provider,
			AccountID:  accountID,
			Succeeded:  succeeded,
			FinishedAt: finishedAt,
		})
	}
	return out, rows.Err()
}

// ListRecentCreditSwitches returns non-abandoned automatic credit switches for
// ownerUserID requested after since, with each switch's resolved target provider.
func (r *WorkerRepo) ListRecentCreditSwitches(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.RecentCreditSwitch, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT COALESCE(lower(ta.provider), ''),
		       COALESCE(ta.id, 0),
		       COALESCE(inst.tool, ''),
		       COALESCE(h.parameters->>'tool', ''),
		       h.requested_at
		FROM handoffs h
		LEFT JOIN actions act ON act.id = h.action_id
		LEFT JOIN installations inst ON inst.id = act.target_installation_id
		LEFT JOIN tool_accounts ta ON ta.id = COALESCE(act.target_tool_account_id, `+installationPrimaryAccountIDSQLFor("inst")+`)
		WHERE h.owner_user_id = $1
		  AND h.trigger_kind = 'auto'
		  AND h.state <> 'abandoned'
		  AND h.credit_switch
		  AND h.requested_at > $2
		ORDER BY h.requested_at DESC
	`, ownerUserID, since)
	if err != nil {
		return nil, fmt.Errorf("list recent credit switches: %w", err)
	}
	defer rows.Close()

	var out []domain.RecentCreditSwitch
	for rows.Next() {
		var (
			provider    string
			accountID   int64
			instTool    string
			paramTool   string
			requestedAt time.Time
		)
		if err := rows.Scan(&provider, &accountID, &instTool, &paramTool, &requestedAt); err != nil {
			return nil, fmt.Errorf("scan recent credit switch: %w", err)
		}
		if provider == "" {
			provider = domain.ToolProvider(instTool)
		}
		if provider == "" {
			provider = domain.ToolProvider(paramTool)
		}
		if provider == "" {
			continue
		}
		out = append(out, domain.RecentCreditSwitch{
			TargetProvider:  provider,
			TargetAccountID: accountID,
			SwitchedAt:      requestedAt.UTC(),
		})
	}
	return out, rows.Err()
}

// CreditPauseNoticeAlreadyPosted reports whether a credit-pause system message
// for (threadID, provider, resetCycle) has already been inserted in messages.
func (r *WorkerRepo) CreditPauseNoticeAlreadyPosted(ctx context.Context, threadID int64, provider, resetCycle string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM messages
			WHERE thread_id = $1
			  AND kind = 'system'
			  AND deleted_at IS NULL
			  AND event = 'invited'
			  AND (event_data->>'cause' = 'credit_exhausted' OR event_data->>'by' = 'credit_exhausted')
			  AND lower(COALESCE(event_data->'credit'->>'provider', event_data->>'provider', '')) = $2
			  AND COALESCE(event_data->'credit'->>'reset_cycle', event_data->>'reset_cycle') = $3
		)
	`, threadID, strings.ToLower(strings.TrimSpace(provider)), resetCycle).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check credit pause notice posted: %w", err)
	}
	return exists, nil
}

func (r *WorkerRepo) ListOpenCreditSessions(ctx context.Context, ownerUserID int64, aliveCutoff time.Time) ([]workerports.CreditSession, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, listOpenCreditSessionsSQL, ownerUserID, aliveCutoff.UTC(),
		domain.ActionTypeSessionSpawn, domain.ActionTypeSessionTerminate)
	if err != nil {
		return nil, fmt.Errorf("list open credit sessions: %w", err)
	}
	defer rows.Close()

	var out []workerports.CreditSession
	for rows.Next() {
		var (
			cs                workerports.CreditSession
			launchBriefJSON   []byte
			launchBriefKeyID  *string
			launchBriefOwner  int64
			launchParamsKey   *string
			launchParamsOwner int64
		)
		if err := rows.Scan(
			&cs.SessionID, &cs.AgentID, &cs.AgentName, &cs.AgentType,
			&cs.MachineID, &cs.MachineName, &cs.OwnerUserID, &cs.OwnerDisplayName,
			&cs.Code, &cs.Role, &cs.Adapter, &cs.ToolAccountID, &cs.InstallationID, &cs.Model, &cs.Reasoning,
			&cs.Repo, &cs.CWD, &cs.SessionKey,
			&cs.StartedAt,
			&cs.LastOwnMessageAt, &cs.WaitingSince, &cs.WaitingThreadIDs,
			&cs.ActiveHandoffID, &cs.ActiveHandoffState,
			&cs.AlreadyRelayed, &cs.CreditSwitchedLineage, &cs.HasPendingTerminate,
			&cs.AbandonedAutoCount, &cs.LastAbandonedAt, &cs.LastOwnerAutoAt,
			&cs.HasHumanThread,
			&cs.LaunchedByAgora, &cs.LaunchOriginThreadID, &launchBriefJSON, &launchBriefKeyID, &launchBriefOwner,
			&cs.NeverWorked,
			&cs.ChainRunning,
			&cs.TurnCutAt, &cs.TurnWaitUntil, &cs.WorkThreadIDs,
			&cs.LaunchParams, &launchParamsKey, &launchParamsOwner,
			&cs.ParentSessionID, &cs.ParentOutageEpisode,
		); err != nil {
			return nil, fmt.Errorf("scan credit session: %w", err)
		}
		if launchBriefJSON, err = r.crypto.openActionJSON(launchBriefOwner, "parameters", launchBriefKeyID, launchBriefJSON); err != nil {
			return nil, fmt.Errorf("open credit session %d launch brief: %w", cs.SessionID, err)
		}
		if cs.LaunchParams, err = r.crypto.openActionJSON(launchParamsOwner, "parameters", launchParamsKey, cs.LaunchParams); err != nil {
			return nil, fmt.Errorf("open credit session %d launch params: %w", cs.SessionID, err)
		}
		if len(launchBriefJSON) > 0 {
			var p struct {
				Brief string `json:"brief"`
			}
			if json.Unmarshal(launchBriefJSON, &p) == nil {
				cs.LaunchBrief = p.Brief
			}
		}
		cs.HasActiveHandoff = cs.ActiveHandoffID != nil
		out = append(out, cs)
	}
	return out, rows.Err()
}

// ListHeldMessages dates, per open session of an owner, the latest message or wake-up
// since a date that was not delivered to it, with the threads it is in where one is held.
func (r *WorkerRepo) ListHeldMessages(ctx context.Context, ownerUserID int64, since time.Time) (map[int64]workerports.HeldMessages, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, MAX(msg.created_at),
		       ARRAY_AGG(DISTINCT msg.thread_id) FILTER (WHERE tp.session_id = s.id)
		FROM messages msg
		JOIN thread_participants tp ON tp.thread_id = msg.thread_id AND msg.id > tp.reads_from
		JOIN sessions s ON s.agent_id = tp.agent_id
		               AND (tp.session_id IS NULL OR tp.session_id = s.id)
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND m.retired_at IS NULL
		  AND a.agent_type <> 'human'
		  AND s.ended_at IS NULL
		  AND msg.created_at > $2
		  AND msg.created_at > s.started_at
		  AND msg.deleted_at IS NULL
		  AND msg.archived_at IS NULL
		  AND (msg.kind <> 'system' OR msg.event = 'wake')
		  AND COALESCE(msg.author_session, 0) <> s.id
		  AND NOT EXISTS (
		      SELECT 1 FROM thread_receipts tr
		      WHERE tr.session_id = s.id
		        AND tr.thread_id = msg.thread_id
		        AND tr.received_upto >= msg.id
		  )
		GROUP BY s.id
	`, ownerUserID, since)
	if err != nil {
		return nil, fmt.Errorf("list held messages: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]workerports.HeldMessages)
	for rows.Next() {
		var (
			id   int64
			held workerports.HeldMessages
		)
		if err := rows.Scan(&id, &held.Since, &held.ThreadIDs); err != nil {
			return nil, fmt.Errorf("scan held messages: %w", err)
		}
		out[id] = held
	}
	return out, rows.Err()
}

func (r *WorkerRepo) ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error) {
	return NewOrchestrationRepo(r.pool).ListInventoryChoicesByMachine(ctx, machineID)
}

func (r *WorkerRepo) CreateAutoHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error) {
	var notePtr *string
	if h.HandoffNote != "" {
		notePtr = &h.HandoffNote
	}
	var reasonPtr *string
	if h.Reason != "" {
		reasonPtr = &h.Reason
	}
	var reqNamePtr *string
	if h.RequesterName != "" {
		reqNamePtr = &h.RequesterName
	}

	creditSwitch := handoffCreditSwitchValue(h.CreditSwitch, h.Parameters)
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var lockedID int64
		if err := q.QueryRow(txCtx, `SELECT id FROM sessions WHERE id = $1 FOR UPDATE`, h.SessionID).Scan(&lockedID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NotFound(apiv3.CodeUnknownSession, fmt.Sprintf("Session %d was not found.", h.SessionID), "Verify the session identifier.")
			}
			return fmt.Errorf("lock session %d for auto handoff: %w", h.SessionID, err)
		}
		existingState, err := (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).GetBlockingHandoffStateBySession(txCtx, h.SessionID)
		if err != nil {
			return err
		}
		if ref := domain.CheckSessionHandoffCreation(h.SessionID, existingState); ref != nil {
			return ref
		}
		sealed, err := r.crypto.sealHandoffInsert(txCtx, q, h.OwnerUserID, h.AgentID, notePtr, reasonPtr, h.Parameters)
		if err != nil {
			return fmt.Errorf("create auto handoff: %w", err)
		}
		err = q.QueryRow(txCtx, `
			INSERT INTO handoffs (
				session_id, agent_id, state,
				requester_kind, requester_agent_id, requester_session_id,
				requester_handle, requester_name, owner_user_id,
				parameters, credit_switch, handoff_note, action_id, reason,
				requested_at, due_at, deposited_at, trigger_kind, content_key_id
			) VALUES (
				$1, $2, $3,
				$4, $5, $6,
				$7, $8, $9,
				$10, $18, $11, $12, $13,
				$14, $15, $16, $17, $19
			)
			RETURNING id
		`,
			h.SessionID, h.AgentID, h.State,
			h.RequesterKind, h.RequesterAgentID, h.RequesterSessionID,
			h.RequesterHandle, reqNamePtr, h.OwnerUserID,
			nullableJSON(sealed.parameters), sealed.handoffNote, h.ActionID, sealed.reason,
			h.RequestedAt, h.DueAt, h.DepositedAt, h.TriggerKind, creditSwitch, sealed.keyID,
		).Scan(&h.ID)
		if err != nil {
			return fmt.Errorf("create auto handoff: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Handoff{}, err
	}
	h.CreditSwitch = creditSwitch
	return h, nil
}

func (r *WorkerRepo) UpdateHandoffRescueLaunch(ctx context.Context, handoffID int64, note string, actionID int64, now time.Time) (bool, error) {
	dueAt := now.Add(15 * time.Minute)
	var updated bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockHandoffForUpdate(txCtx, q,
			`h.id = $1 AND h.state = 'handoff_note'`, handoffID)
		if err != nil || !found {
			return err
		}
		nextParams, err := mergeJSONObjectKey(locked.parameters, "credit_switch", true)
		if err != nil {
			return err
		}
		sealed, err := r.crypto.sealHandoffFields(locked.ownerUserID, locked.keyID, &note, locked.reason, nextParams)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE handoffs
			SET state = 'launch',
			    handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5,
			    action_id = $6,
			    deposited_at = $7,
			    due_at = $8,
			    credit_switch = TRUE
			WHERE id = $1
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, actionID, now, dueAt); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("update handoff %d rescue launch: %w", handoffID, err)
	}
	return updated, nil
}

func (r *WorkerRepo) CreateWorkerAction(ctx context.Context, a domain.Action) (domain.Action, error) {
	if err := domain.CheckGenericActionType(a.Type); err != nil {
		return domain.Action{}, err
	}
	q := QuerierFromContext(ctx, r.pool)
	depth := a.Depth
	if depth < 1 {
		depth = 1
	}
	state := a.State
	if state == "" {
		state = domain.ActionStateRequested
	}
	sealed, err := r.crypto.sealActionInsert(ctx, q, a.TargetInstallationID, a.TargetSessionID, a.TargetToolAccountID, a.Parameters, nil)
	if err != nil {
		return domain.Action{}, fmt.Errorf("create worker action: %w", err)
	}
	err = q.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_session_id, target_installation_id, target_tool_account_id,
			requester_kind, requester_agent_id, requester_session_id, requester_handle,
			origin_thread_id, parent_action_id, depth, state, parameters, content_key_id, requested_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $15, $14)
		RETURNING id
	`,
		a.Type, a.TargetSessionID, a.TargetInstallationID, a.TargetToolAccountID,
		a.RequesterKind, a.RequesterAgentID, a.RequesterSessionID, a.RequesterHandle,
		a.OriginThreadID, a.ParentActionID, depth, state, nullableJSON(sealed.parameters), a.RequestedAt, sealed.keyID,
	).Scan(&a.ID)
	if err != nil {
		return domain.Action{}, fmt.Errorf("create worker action: %w", err)
	}
	a.Depth = depth
	a.State = state
	return a, nil
}

func (r *WorkerRepo) FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error) {
	return (&OrchestrationRepo{pool: r.pool, crypto: r.crypto}).FindSpawnActionForSession(ctx, sessionID, machineID, sessionKey)
}
