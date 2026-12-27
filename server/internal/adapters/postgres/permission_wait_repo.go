package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	workerports "odea/server/internal/ports/worker"
)

var _ orchestrationports.PermissionWaitRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) LockSessionRow(ctx context.Context, sessionID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	var id int64
	// FOR NO KEY UPDATE: the row lock serializes concurrent reports without
	// blocking foreign-key inserts that reference the session row.
	if err := q.QueryRow(ctx, `SELECT id FROM sessions WHERE id = $1 FOR NO KEY UPDATE`, sessionID).Scan(&id); err != nil {
		return fmt.Errorf("lock session %d: %w", sessionID, err)
	}
	return nil
}

func (r *OrchestrationRepo) ListOpenPermissionWaits(ctx context.Context, sessionID int64) ([]domain.OpenPermissionWait, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, COALESCE(parameters->>'depuis', ''), parameters
		FROM actions
		WHERE type = $1 AND target_session_id = $2 AND state = 'requested'
		ORDER BY id
	`, domain.ActionTypePermissionWait, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list open permission waits: %w", err)
	}
	defer rows.Close()
	var out []domain.OpenPermissionWait
	for rows.Next() {
		var (
			o      domain.OpenPermissionWait
			rawPar []byte
		)
		if err := rows.Scan(&o.ID, &o.Key, &rawPar); err != nil {
			return nil, err
		}
		if len(rawPar) > 0 {
			var rec permissionWaitRecord
			if json.Unmarshal(rawPar, &rec) == nil {
				o.HasDescription = rec.Description != ""
			}
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) PermissionWaitExistsForKey(ctx context.Context, sessionID int64, key string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM actions
			WHERE type = $1 AND target_session_id = $2 AND parameters->>'depuis' = $3
		)
	`, domain.ActionTypePermissionWait, sessionID, key).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check permission wait for key: %w", err)
	}
	return exists, nil
}

// permissionWaitRecord is the parameters of a waiting card: the wait it stands
// for, and what the session waits on when it is known.
type permissionWaitRecord struct {
	Depuis      string `json:"depuis"`
	Description string `json:"description,omitempty"`
	Tool        string `json:"tool,omitempty"`
}

// permissionWaitDetail replaces what a waiting card says it waits on.
type permissionWaitDetail struct {
	Description string `json:"description"`
	Tool        string `json:"tool"`
}

func permissionWaitParams(key string, perm *domain.PermissionBlock) permissionWaitRecord {
	p := permissionWaitRecord{Depuis: key}
	if perm != nil {
		p.Tool, p.Description = perm.Tool, perm.Description
	}
	return p
}

func (r *OrchestrationRepo) CreatePermissionWait(ctx context.Context, sessionID int64, key string, perm *domain.PermissionBlock, now time.Time) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	raw, err := json.Marshal(permissionWaitParams(key, perm))
	if err != nil {
		return 0, err
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, 'operator', 'odea', 1, 'requested', $3::jsonb, $4)
		RETURNING id
	`, domain.ActionTypePermissionWait, sessionID, raw, now).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create permission wait: %w", err)
	}
	return id, nil
}

func (r *OrchestrationRepo) SetPermissionWaitDescription(ctx context.Context, id int64, perm *domain.PermissionBlock) error {
	if perm.IsEmpty() {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	raw, err := json.Marshal(permissionWaitDetail{Description: perm.Description, Tool: perm.Tool})
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		UPDATE actions SET parameters = COALESCE(parameters, '{}'::jsonb) || $2::jsonb
		WHERE id = $1 AND type = $3 AND state = 'requested'
	`, id, raw, domain.ActionTypePermissionWait)
	if err != nil {
		return fmt.Errorf("set permission wait description: %w", err)
	}
	return nil
}

func (r *OrchestrationRepo) ClosePermissionWait(ctx context.Context, id int64, state string, result domain.PermissionWaitResult, now time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	raw, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	tag, err := q.Exec(ctx, `
		UPDATE actions
		SET state = $2, result = $3::jsonb, finished_at = $4,
		    parameters = COALESCE(parameters, '{}'::jsonb) - 'description'
		WHERE id = $1 AND type = $5 AND state = 'requested'
	`, id, state, raw, now, domain.ActionTypePermissionWait)
	if err != nil {
		return false, fmt.Errorf("close permission wait %d: %w", id, err)
	}
	return tag.RowsAffected() == 1, nil
}

func closePermissionWaitsOfEndedSessions(ctx context.Context, q Querier, now time.Time) ([]int64, error) {
	rows, err := q.Query(ctx, `
		UPDATE actions a
		SET state = 'cancelled',
		    result = jsonb_build_object('constate', 'session_ended', 'par', 'sweeper', 'session_ended_at', s.ended_at),
		    finished_at = $2,
		    parameters = COALESCE(a.parameters, '{}'::jsonb) - 'description'
		FROM sessions s
		WHERE s.id = a.target_session_id AND s.ended_at IS NOT NULL
		  AND a.type = $1 AND a.state = 'requested'
		RETURNING a.id
	`, domain.ActionTypePermissionWait, now)
	if err != nil {
		return nil, fmt.Errorf("close permission waits of ended sessions: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

var _ orchestrationports.PermissionRequestLifecycleRepository = (*OrchestrationRepo)(nil)

const permissionRequestColumns = `pr.id, pr.request_id, pr.machine_id, pr.session_id, pr.kind, pr.tool, pr.input, pr.input_truncated,
	pr.input_sha256, pr.options, pr.state, pr.decision, pr.reason, pr.decided_by,
	pr.since, pr.expires_on, pr.decided_at, pr.created_at, pr.updated_at`

func (r *OrchestrationRepo) ListOpenPermissionRequestsForSession(ctx context.Context, sessionID int64) ([]domain.PermissionRequest, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `SELECT `+permissionRequestColumns+`
		FROM permission_requests pr
		WHERE pr.session_id = $1 AND pr.state = 'open'
		ORDER BY pr.id`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list open permission requests for session %d: %w", sessionID, err)
	}
	defer rows.Close()
	var out []domain.PermissionRequest
	for rows.Next() {
		pr, err := scanPermissionRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) MarkPermissionRequestDelivered(ctx context.Context, requestID string, now time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE permission_requests SET delivered_at = $2
		WHERE request_id = $1 AND delivered_at IS NULL AND state IN ('allowed', 'denied')
	`, requestID, now)
	if err != nil {
		return false, fmt.Errorf("mark permission request delivered: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// SweepPermissionRequests closes the open permission requests whose session
// has ended (cancelled) or whose deadline has passed (expired) and returns the
// closed request IDs with their final state.
func sweepPermissionRequests(ctx context.Context, q Querier, now time.Time) ([]workerports.SweptPermissionRequest, error) {
	rows, err := q.Query(ctx, `
		UPDATE permission_requests pr
		SET state = CASE WHEN s.ended_at IS NOT NULL THEN 'cancelled' ELSE 'expired' END,
		    reason = CASE WHEN s.ended_at IS NOT NULL THEN 'session_ended' ELSE 'expired' END,
		    decided_at = COALESCE(pr.decided_at, $1),
		    updated_at = $1,
		    input = NULL
		FROM sessions s
		WHERE s.id = pr.session_id AND pr.state = 'open'
		  AND (s.ended_at IS NOT NULL OR pr.expires_on <= $1)
		RETURNING pr.id, pr.request_id, pr.machine_id, pr.session_id, pr.state
	`, now)
	if err != nil {
		return nil, fmt.Errorf("sweep permission requests: %w", err)
	}
	defer rows.Close()
	var out []workerports.SweptPermissionRequest
	for rows.Next() {
		var sw workerports.SweptPermissionRequest
		if err := rows.Scan(&sw.ID, &sw.RequestID, &sw.MachineID, &sw.SessionID, &sw.State); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) ClosePermissionWaitsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error) {
	return closePermissionWaitsOfEndedSessions(ctx, QuerierFromContext(ctx, r.pool), now)
}

func (r *WorkerRepo) SweepPermissionRequests(ctx context.Context, now time.Time) ([]workerports.SweptPermissionRequest, error) {
	return sweepPermissionRequests(ctx, QuerierFromContext(ctx, r.pool), now)
}
