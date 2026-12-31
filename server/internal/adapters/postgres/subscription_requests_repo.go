package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

var (
	_ toolaccountsports.SubscriptionRequestRepository = (*OrchestrationRepo)(nil)
	_ toolaccountsports.ThreadLines                   = (*OrchestrationRepo)(nil)
)

const entrustmentColumns = `e.id, e.owner_user_id, e.tool_account_id, COALESCE(e.machine_id, 0), COALESCE(e.account_key, ''), e.stops_tools,
	       e.requester_session_id, e.thread_id, e.action_id, e.state, COALESCE(e.failure, ''),
	       e.created_at, e.expires_at, e.closed_at, e.answered_by, ta.label, COALESCE(m.name, ''),
	       e.change, COALESCE(e.value_before, ''), COALESCE(e.value_asked, ''), e.message_id`

const entrustmentSelect = `
	SELECT ` + entrustmentColumns + `
	FROM credential_entrustments e
	JOIN tool_accounts ta ON ta.id = e.tool_account_id
	LEFT JOIN machines m ON m.id = e.machine_id
`

func scanEntrustment(row pgx.Row) (toolaccountsports.SubscriptionRequest, error) {
	var out toolaccountsports.SubscriptionRequest
	var state, failure, change string
	err := row.Scan(&out.ID, &out.OwnerUserID, &out.ToolAccountID, &out.MachineID, &out.AccountKey, &out.StopsTools,
		&out.RequesterSessionID, &out.ThreadID, &out.ActionID, &state, &failure,
		&out.CreatedAt, &out.ExpiresAt, &out.ClosedAt, &out.AnsweredBy, &out.Label, &out.Machine,
		&change, &out.ValueBefore, &out.ValueAsked, &out.MessageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return toolaccountsports.SubscriptionRequest{}, domain.ErrNotFound
	}
	if err != nil {
		return toolaccountsports.SubscriptionRequest{}, fmt.Errorf("scan key entrustment: %w", err)
	}
	out.State = apiv3.CredentialEntrustmentState(state)
	out.Failure = apiv3.CredentialEntrustmentFailure(failure)
	out.Change = apiv3.SubscriptionSetting(change)
	return out, nil
}

func (r *OrchestrationRepo) RecordRequest(ctx context.Context, request domain.SubscriptionRequest) (toolaccountsports.SubscriptionRequest, bool, error) {
	var out toolaccountsports.SubscriptionRequest
	var created bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		if _, err := querier.Exec(txCtx, `
			WITH closed AS (
				UPDATE credential_entrustments SET state = 'expired', closed_at = $2
				WHERE tool_account_id = $1 AND state IN ('pending', 'approved') AND expires_at <= $2
				RETURNING action_id
			)
			UPDATE actions SET state = 'cancelled', finished_at = $2
			WHERE id IN (SELECT action_id FROM closed) AND state IN ('requested', 'in_progress')
		`, request.ToolAccountID, request.CreatedAt); err != nil {
			return fmt.Errorf("expire key entrustments of account %d: %w", request.ToolAccountID, err)
		}
		stops := request.StopsTools
		if stops == nil {
			stops = []string{}
		}
		change := request.Change
		if change == "" {
			change = apiv3.SubscriptionSettingEntrustKey
		}
		tag, err := querier.Exec(txCtx, `
			INSERT INTO credential_entrustments
				(owner_user_id, tool_account_id, machine_id, account_key, stops_tools, requester_session_id, thread_id, created_at, expires_at,
				 change, value_before, value_asked)
			VALUES ($1, $2, NULLIF($3::bigint, 0), NULLIF($4, ''), $5, $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''))
			ON CONFLICT (tool_account_id) WHERE state IN ('pending', 'approved') DO NOTHING
		`, request.OwnerUserID, request.ToolAccountID, request.MachineID, request.AccountKey, stops,
			request.RequesterSessionID, request.ThreadID, request.CreatedAt, request.ExpiresAt,
			string(change), request.ValueBefore, request.ValueAsked)
		if err != nil {
			return fmt.Errorf("record key entrustment of account %d: %w", request.ToolAccountID, err)
		}
		created = tag.RowsAffected() == 1
		out, err = scanEntrustment(querier.QueryRow(txCtx, entrustmentSelect+
			` WHERE e.tool_account_id = $1 AND e.state IN ('pending', 'approved') FOR UPDATE OF e`, request.ToolAccountID))
		return err
	})
	if err != nil {
		return toolaccountsports.SubscriptionRequest{}, false, err
	}
	return out, created, nil
}

func (r *OrchestrationRepo) LockRequest(ctx context.Context, ownerUserID, requestID int64) (toolaccountsports.SubscriptionRequest, error) {
	return scanEntrustment(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		entrustmentSelect+` WHERE e.id = $1 AND e.owner_user_id = $2 FOR UPDATE OF e`, requestID, ownerUserID))
}

func (r *OrchestrationRepo) LockRequestByAction(ctx context.Context, actionID int64) (toolaccountsports.SubscriptionRequest, error) {
	return scanEntrustment(QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		entrustmentSelect+` WHERE e.action_id = $1 FOR UPDATE OF e`, actionID))
}

func (r *OrchestrationRepo) SaveRequest(ctx context.Context, request domain.SubscriptionRequest) error {
	stops := request.StopsTools
	if stops == nil {
		stops = []string{}
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE credential_entrustments
		SET state = $2, failure = NULLIF($3, ''), action_id = $4, expires_at = $5, closed_at = $6, answered_by = $7, stops_tools = $8, message_id = $9
		WHERE id = $1
	`, request.ID, string(request.State), string(request.Failure), request.ActionID,
		request.ExpiresAt, request.ClosedAt, request.AnsweredBy, stops, request.MessageID); err != nil {
		return fmt.Errorf("save key entrustment %d: %w", request.ID, err)
	}
	return nil
}

func (r *OrchestrationRepo) ExpireRequests(ctx context.Context, now time.Time) ([]toolaccountsports.SubscriptionRequest, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		WITH closed AS (
			UPDATE credential_entrustments SET state = 'expired', closed_at = $1
			WHERE state IN ('pending', 'approved') AND expires_at <= $1
			RETURNING *
		), dropped AS (
			UPDATE actions SET state = 'cancelled', finished_at = $1
			WHERE id IN (SELECT action_id FROM closed) AND state IN ('requested', 'in_progress')
		)
		SELECT `+entrustmentColumns+`
		FROM closed e
		JOIN tool_accounts ta ON ta.id = e.tool_account_id
		LEFT JOIN machines m ON m.id = e.machine_id
		ORDER BY e.id
	`, now)
	if err != nil {
		return nil, fmt.Errorf("expire key entrustments: %w", err)
	}
	defer rows.Close()
	var out []toolaccountsports.SubscriptionRequest
	for rows.Next() {
		request, err := scanEntrustment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, request)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate expired key entrustments: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) RecordProviderAnswer(ctx context.Context, accountID int64, answer domain.CredentialState) (toolaccountsports.SubscriptionRequest, error) {
	var recorded string
	switch answer {
	case domain.CredentialStateValid:
		recorded = "valid"
	case domain.CredentialStateRevokedByProvider:
		recorded = "refused"
	case domain.CredentialStateExhausted:
		recorded = "exhausted"
	default:
		return toolaccountsports.SubscriptionRequest{}, domain.ErrNotFound
	}
	querier := QuerierFromContext(ctx, r.pool)
	var requestID int64
	err := querier.QueryRow(ctx, `
		UPDATE credential_entrustments SET provider_answer = $2
		WHERE id = (
			SELECT id FROM credential_entrustments
			WHERE tool_account_id = $1 AND state = 'done' AND change = 'entrust_key'
			ORDER BY id DESC LIMIT 1
		) AND provider_answer IS NULL
		RETURNING id
	`, accountID, recorded).Scan(&requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return toolaccountsports.SubscriptionRequest{}, domain.ErrNotFound
	}
	if err != nil {
		return toolaccountsports.SubscriptionRequest{}, fmt.Errorf("record provider answer of account %d: %w", accountID, err)
	}
	return scanEntrustment(querier.QueryRow(ctx, entrustmentSelect+` WHERE e.id = $1`, requestID))
}

func (r *OrchestrationRepo) SessionInThread(ctx context.Context, ownerUserID, threadID, sessionID int64) (bool, error) {
	var in bool
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM sessions s
			JOIN thread_participants tp ON tp.agent_id = s.agent_id AND (tp.session_id IS NULL OR tp.session_id = s.id)
			JOIN threads t ON t.id = tp.thread_id AND t.archived_at IS NULL
			WHERE s.id = $3 AND tp.thread_id = $2 AND s.ended_at IS NULL AND t.owner_user_id = $1
		)
	`, ownerUserID, threadID, sessionID).Scan(&in); err != nil {
		return false, fmt.Errorf("read session %d in thread %d: %w", sessionID, threadID, err)
	}
	return in, nil
}

func (r *OrchestrationRepo) NotifyRequester(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return r.NotifyTerminationRequester(ctx, sessionID, line, now)
}
