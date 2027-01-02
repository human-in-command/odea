package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
	workerports "odea/server/internal/ports/worker"
)

var _ runtimeports.PermissionWaitRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) LockSessionRows(ctx context.Context, sessionIDs []int64) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	ids := slices.Clone(sessionIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	q := QuerierFromContext(ctx, r.pool)
	// ORDER BY id ASC + FOR NO KEY UPDATE: locks rows in ascending id order so
	// concurrent batches never deadlock, without blocking foreign-key inserts.
	rows, err := q.Query(ctx, `SELECT id FROM sessions WHERE id = ANY($1::bigint[]) ORDER BY id ASC FOR NO KEY UPDATE`, ids)
	if err != nil {
		return fmt.Errorf("lock sessions (%d): %w", len(ids), err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scan locked session: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("lock sessions (%d): %w", len(ids), err)
	}
	return nil
}

func (r *OrchestrationRepo) ListOpenPermissionWaitsBatch(ctx context.Context, sessionIDs []int64) (map[int64][]domain.OpenPermissionWait, error) {
	out := make(map[int64][]domain.OpenPermissionWait, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT a.target_session_id, a.id, COALESCE(a.parameters->>'since', ''), a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+`
		FROM actions a
		WHERE a.type = $1 AND a.target_session_id = ANY($2::bigint[]) AND a.state = 'requested'
		ORDER BY a.target_session_id ASC, a.id ASC
	`, domain.ActionTypePermissionWait, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list open permission waits (%d sessions): %w", len(sessionIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			sessionID   int64
			o           domain.OpenPermissionWait
			rawPar      []byte
			keyID       *string
			ownerUserID int64
		)
		if err := rows.Scan(&sessionID, &o.ID, &o.Key, &rawPar, &keyID, &ownerUserID); err != nil {
			return nil, err
		}
		if rawPar, err = r.crypto.openActionJSON(ownerUserID, "parameters", keyID, rawPar); err != nil {
			return nil, err
		}
		if len(rawPar) > 0 {
			var rec permissionWaitRecord
			if json.Unmarshal(rawPar, &rec) == nil {
				o.HasDescription = rec.Description != ""
			}
		}
		out[sessionID] = append(out[sessionID], o)
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) PermissionWaitExistsForKey(ctx context.Context, sessionID int64, key string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM actions
			WHERE type = $1 AND target_session_id = $2 AND parameters->>'since' = $3
		)
	`, domain.ActionTypePermissionWait, sessionID, key).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check permission wait for key: %w", err)
	}
	return exists, nil
}

type permissionWaitRecord struct {
	Since       string `json:"since"`
	Description string `json:"description,omitempty"`
	Tool        string `json:"tool,omitempty"`
}

type permissionWaitDetail struct {
	Description string `json:"description"`
	Tool        string `json:"tool"`
}

func permissionWaitParams(key string, perm *domain.PermissionBlock) permissionWaitRecord {
	p := permissionWaitRecord{Since: key}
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
	sealed, err := r.crypto.sealActionInsert(ctx, q, nil, &sessionID, nil, raw, nil)
	if err != nil {
		return 0, fmt.Errorf("create permission wait: %w", err)
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, content_key_id, requested_at)
		VALUES ($1, $2, 'operator', 'odea', 1, 'requested', $3::jsonb, $5, $4)
		RETURNING id
	`, domain.ActionTypePermissionWait, sessionID, sealed.parameters, now, sealed.keyID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create permission wait: %w", err)
	}
	return id, nil
}

func (r *OrchestrationRepo) SetPermissionWaitDescription(ctx context.Context, id int64, perm *domain.PermissionBlock) error {
	if perm.IsEmpty() {
		return nil
	}
	raw, err := json.Marshal(permissionWaitDetail{Description: perm.Description, Tool: perm.Tool})
	if err != nil {
		return err
	}
	err = withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q,
			`a.id = $1 AND a.type = $2 AND a.state = 'requested'`, id, domain.ActionTypePermissionWait)
		if err != nil || !found {
			return err
		}
		nextParams, err := mergeJSONObject(locked.parameters, raw)
		if err != nil {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, nextParams, locked.result)
		if err != nil {
			return err
		}
		_, err = q.Exec(txCtx, `
			UPDATE actions
			SET parameters = $2, result = $3, content_key_id = $4
			WHERE id = $1
		`, id, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID)
		return err
	})
	if err != nil {
		return fmt.Errorf("set permission wait description: %w", err)
	}
	return nil
}

func (r *OrchestrationRepo) ClosePermissionWait(ctx context.Context, id int64, state string, result domain.PermissionWaitResult, now time.Time) (bool, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return false, err
	}
	var closed bool
	err = withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q,
			`a.id = $1 AND a.type = $2 AND a.state = 'requested'`, id, domain.ActionTypePermissionWait)
		if err != nil || !found {
			return err
		}
		nextParams, err := deleteJSONObjectKey(locked.parameters, "description")
		if err != nil {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, nextParams, raw)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET state = $2, parameters = $3, result = $4, content_key_id = $5, finished_at = $6
			WHERE id = $1
		`, id, state, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, now); err != nil {
			return err
		}
		closed = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("close permission wait %d: %w", id, err)
	}
	return closed, nil
}

type lockedEndedPermissionWait struct {
	id          int64
	params      []byte
	keyID       *string
	ownerUserID int64
	endedAt     time.Time
}

func closePermissionWaitsOfEndedSessions(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, now time.Time) ([]int64, error) {
	var ids []int64
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		list, err := lockEndedSessionPermissionWaits(txCtx, q)
		if err != nil {
			return err
		}
		for _, w := range list {
			if err := cancelOneEndedPermissionWait(txCtx, q, crypto, w, now); err != nil {
				return err
			}
			ids = append(ids, w.id)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("close permission waits of ended sessions: %w", err)
	}
	return ids, nil
}

func lockEndedSessionPermissionWaits(ctx context.Context, q Querier) ([]lockedEndedPermissionWait, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+`, s.ended_at
		FROM actions a
		JOIN sessions s ON s.id = a.target_session_id
		WHERE s.ended_at IS NOT NULL
		  AND a.type = $1 AND a.state = 'requested'
		ORDER BY a.id ASC
		FOR UPDATE OF a
	`, domain.ActionTypePermissionWait)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []lockedEndedPermissionWait
	for rows.Next() {
		var w lockedEndedPermissionWait
		if err := rows.Scan(&w.id, &w.params, &w.keyID, &w.ownerUserID, &w.endedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

func cancelOneEndedPermissionWait(ctx context.Context, q Querier, crypto contentCrypto, w lockedEndedPermissionWait, now time.Time) error {
	plainParams, err := crypto.openActionJSON(w.ownerUserID, "parameters", w.keyID, w.params)
	if err != nil {
		return err
	}
	nextParams, err := deleteJSONObjectKey(plainParams, "description")
	if err != nil {
		return err
	}
	resJSON, err := json.Marshal(struct {
		Constate       string    `json:"constate"`
		Par            string    `json:"par"`
		SessionEndedAt time.Time `json:"session_ended_at"`
	}{
		Constate:       "session_ended",
		Par:            "sweeper",
		SessionEndedAt: w.endedAt,
	})
	if err != nil {
		return err
	}
	sealed, err := crypto.sealActionFields(w.ownerUserID, w.keyID, nextParams, resJSON)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		UPDATE actions
		SET state = 'cancelled', parameters = $2, result = $3, content_key_id = $4, finished_at = $5
		WHERE id = $1
	`, w.id, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, now)
	return err
}

var _ runtimeports.PermissionRequestLifecycleRepository = (*OrchestrationRepo)(nil)

var permissionRequestColumns = `pr.id, pr.request_id, pr.machine_id, pr.session_id, pr.kind, pr.tool, pr.input, pr.input_truncated,
	pr.input_sha256, pr.options, pr.state, pr.decision, pr.reason, pr.decided_by,
	pr.since, pr.expires_on, pr.decided_at, pr.created_at, pr.updated_at, pr.content_key_id, ` + permissionRequestOwnerUserIDSQL("pr")

func (r *OrchestrationRepo) ListOpenPermissionRequestsBatch(ctx context.Context, sessionIDs []int64) (map[int64][]domain.PermissionRequest, error) {
	out := make(map[int64][]domain.PermissionRequest, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `SELECT `+permissionRequestColumns+`
		FROM permission_requests pr
		WHERE pr.session_id = ANY($1::bigint[]) AND pr.state = 'open'
		ORDER BY pr.session_id ASC, pr.id ASC`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list open permission requests (%d sessions): %w", len(sessionIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		pr, err := r.crypto.scanPermissionRequest(rows)
		if err != nil {
			return nil, err
		}
		out[pr.SessionID] = append(out[pr.SessionID], pr)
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

func sweepPermissionRequests(ctx context.Context, pool *pgxpool.Pool, crypto contentCrypto, now time.Time) ([]workerports.SweptPermissionRequest, error) {
	var out []workerports.SweptPermissionRequest
	err := withinTxIfNeeded(ctx, pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, pool)
		rows, err := q.Query(txCtx, `
			SELECT pr.id, pr.request_id, pr.machine_id, pr.session_id,
			       CASE WHEN s.ended_at IS NOT NULL THEN 'cancelled' ELSE 'expired' END,
			       CASE WHEN s.ended_at IS NOT NULL THEN 'session_ended' ELSE 'expired' END,
			       pr.options, pr.content_key_id, `+permissionRequestOwnerUserIDSQL("pr")+`
			FROM permission_requests pr
			JOIN sessions s ON s.id = pr.session_id
			WHERE pr.state = 'open'
			  AND (s.ended_at IS NOT NULL OR pr.expires_on <= $1)
			ORDER BY pr.id ASC
			FOR UPDATE OF pr
		`, now)
		if err != nil {
			return err
		}
		type lockedPerm struct {
			sw          workerports.SweptPermissionRequest
			reason      string
			options     []byte
			keyID       *string
			ownerUserID int64
		}
		var list []lockedPerm
		for rows.Next() {
			var item lockedPerm
			if err := rows.Scan(&item.sw.ID, &item.sw.RequestID, &item.sw.MachineID, &item.sw.SessionID,
				&item.sw.State, &item.reason, &item.options, &item.keyID, &item.ownerUserID); err != nil {
				rows.Close()
				return err
			}
			list = append(list, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, item := range list {
			plainOpts, err := crypto.openPermissionJSON(item.ownerUserID, "options", item.keyID, item.options)
			if err != nil {
				return err
			}
			reasonCopy := item.reason
			sealed, err := crypto.sealPermissionRequestFields(item.ownerUserID, item.keyID, nil, plainOpts, &reasonCopy)
			if err != nil {
				return err
			}
			if _, err := q.Exec(txCtx, `
				UPDATE permission_requests
				SET state = $2,
				    reason = $3,
				    decided_at = COALESCE(decided_at, $4),
				    updated_at = $4,
				    input = NULL,
				    options = $5,
				    content_key_id = $6
				WHERE id = $1
			`, item.sw.ID, item.sw.State, sealed.reason, now, sealed.options, sealed.keyID); err != nil {
				return err
			}
			out = append(out, item.sw)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sweep permission requests: %w", err)
	}
	return out, nil
}

func (r *WorkerRepo) ClosePermissionWaitsOfEndedSessions(ctx context.Context, now time.Time) ([]int64, error) {
	return closePermissionWaitsOfEndedSessions(ctx, r.pool, r.crypto, now)
}

func (r *WorkerRepo) SweepPermissionRequests(ctx context.Context, now time.Time) ([]workerports.SweptPermissionRequest, error) {
	return sweepPermissionRequests(ctx, r.pool, r.crypto, now)
}
