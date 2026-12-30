package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

var _ orchestrationports.SessionTerminationRequestRepository = (*OrchestrationRepo)(nil)

const terminationRequestColumns = `id, owner_user_id, target_session_id, requester_session_id, reason, content_key_id, state, created_at, closed_at`

func terminationRequestReasonScope(ownerUserID int64) domain.ContentScope {
	return domain.OwnerContentScope("session_termination_requests", "reason", ownerUserID)
}

func (r *OrchestrationRepo) scanTerminationRequest(row pgx.Row, extra ...any) (domain.SessionTerminationRequest, error) {
	var req domain.SessionTerminationRequest
	var keyID *string
	var state string
	dest := append([]any{&req.ID, &req.OwnerUserID, &req.TargetSessionID, &req.RequesterSessionID, &req.Reason, &keyID, &state, &req.CreatedAt, &req.ClosedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionTerminationRequest{}, domain.ErrNotFound
		}
		return domain.SessionTerminationRequest{}, fmt.Errorf("scan termination request: %w", err)
	}
	reason, err := r.crypto.readContentText(terminationRequestReasonScope(req.OwnerUserID), keyID, req.Reason)
	if err != nil {
		return domain.SessionTerminationRequest{}, fmt.Errorf("open session_termination_requests.reason: %w", err)
	}
	req.Reason = reason
	req.State = domain.SessionTerminationRequestState(state)
	return req, nil
}

func (r *OrchestrationRepo) RecordTerminationRequest(ctx context.Context, req domain.SessionTerminationRequest) (domain.SessionTerminationRequest, bool, error) {
	stored, keyID, err := r.crypto.sealContentText(terminationRequestReasonScope(req.OwnerUserID), req.Reason)
	if err != nil {
		return domain.SessionTerminationRequest{}, false, fmt.Errorf("seal session_termination_requests.reason: %w", err)
	}
	var out domain.SessionTerminationRequest
	var created bool
	err = withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		var scanErr error
		out, scanErr = r.scanTerminationRequest(QuerierFromContext(txCtx, r.pool).QueryRow(txCtx, `
			WITH target AS (
				SELECT id FROM sessions WHERE id = $2 AND ended_at IS NULL FOR SHARE
			)
			INSERT INTO session_termination_requests
				(owner_user_id, target_session_id, requester_session_id, reason, content_key_id, created_at)
			SELECT $1, target.id, $3, $4, $5, $6 FROM target
			ON CONFLICT (target_session_id) WHERE state = 'pending'
			DO UPDATE SET target_session_id = EXCLUDED.target_session_id
			RETURNING `+terminationRequestColumns+`, (xmax = 0)
		`, req.OwnerUserID, req.TargetSessionID, req.RequesterSessionID, stored, keyID, req.CreatedAt), &created)
		return scanErr
	})
	if err != nil {
		return domain.SessionTerminationRequest{}, false, fmt.Errorf("record termination request for session %d: %w", req.TargetSessionID, err)
	}
	return out, created, nil
}

func (r *OrchestrationRepo) ListPendingTerminationRequests(ctx context.Context, ownerUserID int64) ([]domain.SessionTerminationRequest, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT `+terminationRequestColumns+`
		FROM session_termination_requests
		WHERE owner_user_id = $1 AND state = 'pending'
		ORDER BY id
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list pending termination requests: %w", err)
	}
	defer rows.Close()
	out := []domain.SessionTerminationRequest{}
	for rows.Next() {
		req, scanErr := r.scanTerminationRequest(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, req)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending termination requests: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) LockTerminationRequest(ctx context.Context, ownerUserID, requestID int64) (domain.SessionTerminationRequest, error) {
	q := QuerierFromContext(ctx, r.pool)
	var targetID int64
	if err := q.QueryRow(ctx, `
		SELECT s.id
		FROM session_termination_requests tr
		JOIN sessions s ON s.id = tr.target_session_id
		WHERE tr.id = $1 AND tr.owner_user_id = $2
		FOR NO KEY UPDATE OF s
	`, requestID, ownerUserID).Scan(&targetID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionTerminationRequest{}, domain.ErrNotFound
		}
		return domain.SessionTerminationRequest{}, fmt.Errorf("lock target of termination request %d: %w", requestID, err)
	}
	return r.scanTerminationRequest(q.QueryRow(ctx, `
		SELECT `+terminationRequestColumns+`
		FROM session_termination_requests
		WHERE id = $1 AND owner_user_id = $2
		FOR UPDATE
	`, requestID, ownerUserID))
}

func (r *OrchestrationRepo) AnswerTerminationRequest(ctx context.Context, requestID int64, state domain.SessionTerminationRequestState, answeredBy int64, now time.Time) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE session_termination_requests
		SET state = $2, answered_by = $3, closed_at = $4
		WHERE id = $1 AND state = 'pending'
	`, requestID, string(state), answeredBy, now)
	if err != nil {
		return fmt.Errorf("answer termination request %d: %w", requestID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("answer termination request %d: %w", requestID, domain.ErrNotFound)
	}
	return nil
}

func (r *OrchestrationRepo) NotifyTerminationRequester(ctx context.Context, requesterSessionID int64, line string, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	var agentID int64
	var openSessionID *int64
	if err := q.QueryRow(ctx, `
		SELECT agent_id, CASE WHEN ended_at IS NULL THEN id END FROM sessions WHERE id = $1
	`, requesterSessionID).Scan(&agentID, &openSessionID); err != nil {
		return fmt.Errorf("read termination requester session %d: %w", requesterSessionID, err)
	}
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, q, agentID, nil, line)
	if err != nil {
		return fmt.Errorf("seal termination refusal notice: %w", err)
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO breadcrumbs (to_agent, kind, line, created_at, to_session, content_key_id)
		VALUES ($1, 'signal', $2, $3, $4, $5)
	`, agentID, storedLine, now, openSessionID, keyID); err != nil {
		return fmt.Errorf("insert termination refusal notice: %w", err)
	}
	return nil
}
