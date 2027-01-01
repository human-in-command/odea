package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIThreadPermissionsRepository = (*UIRepo)(nil)
	_ uiports.UIReconnectStreamsRepository  = (*UIRepo)(nil)
)

func (r *UIRepo) ListOpenThreadPermissions(ctx context.Context, threadID, ownerUserID int64, now time.Time) ([]uiports.ThreadPermissionRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT pr.id, pr.request_id, pr.session_id, pr.kind, COALESCE(pr.tool, ''),
		       pr.input, pr.input_truncated, COALESCE(pr.input_sha256, ''),
		       pr.options, pr.content_key_id, `+permissionRequestOwnerUserIDSQL("pr")+`, pr.state, pr.since, pr.expires_on, pr.created_at,
		       s.code, s.role, a.name || '@' || m.name, COALESCE(a.agent_type, ''),
		       COALESCE(a.repo, ''), m.name
		FROM permission_requests pr
		JOIN sessions s ON s.id = pr.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $2
		  AND pr.state = 'open'
		  AND pr.decided_at IS NULL
		  AND s.ended_at IS NULL
		  AND (pr.expires_on IS NULL OR pr.expires_on > $3)
		  AND EXISTS (
		      SELECT 1
		      FROM thread_participants tp
		      WHERE tp.thread_id = $1
		        AND (tp.session_id = s.id OR (tp.agent_id = a.id AND tp.session_id IS NULL))
		  )
		ORDER BY COALESCE(pr.since, pr.created_at) ASC, pr.id ASC
	`, threadID, ownerUserID, now)
	if err != nil {
		return nil, fmt.Errorf("list thread permissions: %w", err)
	}
	defer rows.Close()

	var out []uiports.ThreadPermissionRow
	for rows.Next() {
		var (
			row         uiports.ThreadPermissionRow
			keyID       *string
			permOwnerID int64
		)
		if err := rows.Scan(
			&row.ID, &row.RequestID, &row.SessionID, &row.Kind, &row.Tool,
			&row.InputRaw, &row.InputTruncated, &row.InputSHA256,
			&row.OptionsRaw, &keyID, &permOwnerID, &row.State, &row.Since, &row.ExpiresOn, &row.CreatedAt,
			&row.SessionCode, &row.SessionRole, &row.Handle, &row.AgentType,
			&row.Repo, &row.Machine,
		); err != nil {
			return nil, fmt.Errorf("scan permission request: %w", err)
		}
		if row.InputRaw, err = r.crypto.openPermissionJSON(permOwnerID, "input", keyID, row.InputRaw); err != nil {
			return nil, fmt.Errorf("open permission request %d input: %w", row.ID, err)
		}
		if row.OptionsRaw, err = r.crypto.openPermissionJSON(permOwnerID, "options", keyID, row.OptionsRaw); err != nil {
			return nil, fmt.Errorf("open permission request %d options: %w", row.ID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permission requests: %w", err)
	}
	return out, nil
}

func (r *UIRepo) ListOpenThreadSessionIDs(ctx context.Context, threadID int64) (map[int64]struct{}, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id FROM sessions s
		WHERE s.ended_at IS NULL
		  AND EXISTS (
		      SELECT 1 FROM thread_participants tp
		      WHERE tp.thread_id = $1 AND tp.agent_id = s.agent_id
		        AND (tp.session_id IS NULL OR tp.session_id = s.id)
		  )
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list open thread session ids: %w", err)
	}
	defer rows.Close()

	out := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan thread session id: %w", err)
		}
		out[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread session ids: %w", err)
	}
	return out, nil
}

func (r *UIRepo) OwnedActiveMachineExists(ctx context.Context, machineID, ownerUserID int64) (bool, error) {
	var owned bool
	if err := r.q(ctx).QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM machines
			WHERE id = $1 AND owner_user_id = $2 AND retired_at IS NULL
		)
	`, machineID, ownerUserID).Scan(&owned); err != nil {
		return false, fmt.Errorf("verify machine ownership: %w", err)
	}
	return owned, nil
}

func (r *UIRepo) CreateReconnectStream(ctx context.Context, params uiports.CreateReconnectStreamParams) error {
	_, err := r.q(ctx).Exec(ctx, `
		INSERT INTO reconnect_streams (id, owner_user_id, machine_id, card_id, tool, step, created_at, updated_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'request', $6, $6, $7)
	`, params.ID, params.OwnerUserID, params.MachineID, params.CardID, params.Tool, params.Now, params.ExpiresAt)
	if err != nil {
		return fmt.Errorf("start reconnect stream: %w", err)
	}
	return nil
}

func (r *UIRepo) GetReconnectStream(ctx context.Context, streamID string, ownerUserID int64) (uiports.ReconnectStreamView, error) {
	out := uiports.ReconnectStreamView{ID: streamID}
	err := r.q(ctx).QueryRow(ctx, `
		SELECT tool, step, url, user_code, awaiting_code, message, expires_at
		FROM reconnect_streams
		WHERE id = $1 AND owner_user_id = $2
	`, streamID, ownerUserID).Scan(
		&out.Tool, &out.Step, &out.URL, &out.UserCode,
		&out.AwaitingCode, &out.Message, &out.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return uiports.ReconnectStreamView{}, domain.ErrNotFound
	}
	if err != nil {
		return uiports.ReconnectStreamView{}, fmt.Errorf("get reconnect %q: %w", streamID, err)
	}
	return out, nil
}
