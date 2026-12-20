package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var _ ports.UIMachinesRepository = (*UIRepo)(nil)

func (r *UIRepo) LookupMachineForInstallCode(ctx context.Context, ownerUserID int64, machineName string) (ports.UIInstallMachineLookup, error) {
	out := ports.UIInstallMachineLookup{
		Return: domain.MachineReturn{Name: machineName},
	}
	// A retired machine too: its code brings it back.
	err := r.q(ctx).QueryRow(ctx, `
			SELECT m.id, m.is_operator, m.retired_at, COALESCE(target.name, '')
			FROM machines m
			LEFT JOIN machines target ON target.id = m.merged_into_machine_id
			WHERE m.owner_user_id = $1 AND m.name = $2 AND (m.retired_at IS NULL OR NOT m.is_operator)
		`, ownerUserID, machineName).Scan(&out.ID, &out.IsOperator, &out.Return.RetiredAt, &out.Return.MergedInto)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.UIInstallMachineLookup{}, domain.ErrNotFound
		}
		return ports.UIInstallMachineLookup{}, fmt.Errorf("lookup machine %q: %w", machineName, err)
	}
	return out, nil
}

func (r *UIRepo) CreateInstallationCode(ctx context.Context, ownerUserID int64, codeHash string, machineID *int64, now time.Time, createdBy string, expiresAt time.Time) error {
	if _, err := r.q(ctx).Exec(ctx, `
		INSERT INTO installation_codes (owner_user_id, code_hash, machine_id, created_at, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, ownerUserID, codeHash, machineID, now, createdBy, expiresAt); err != nil {
		return fmt.Errorf("create installation code: %w", err)
	}
	return nil
}

func (r *UIRepo) ListActiveOwnedMachineIDs(ctx context.Context, ownerUserID int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, `SELECT id FROM machines WHERE owner_user_id = $1 AND retired_at IS NULL`, ownerUserID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (r *UIRepo) SetToolAccountLaunchWeight(ctx context.Context, accountID, ownerUserID int64, weight domain.LaunchWeight, now time.Time) (string, error) {
	var provider string
	err := r.q(ctx).QueryRow(ctx, `
		INSERT INTO launch_weights (owner_user_id, provider, weight, decided_at)
		SELECT owner_user_id, lower(provider), $3, $4
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2
		ON CONFLICT (owner_user_id, provider)
		DO UPDATE SET weight = EXCLUDED.weight, decided_at = EXCLUDED.decided_at
		RETURNING provider
	`, accountID, ownerUserID, string(weight), now).Scan(&provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("set launch weight: %w", err)
	}
	return provider, nil
}

func (r *UIRepo) EnsureReconnectTable(ctx context.Context) error {
	_, err := r.q(ctx).Exec(ctx, `
		CREATE TABLE IF NOT EXISTS reconnect_streams (
			id            TEXT PRIMARY KEY,
			owner_user_id BIGINT NOT NULL REFERENCES users(id),
			machine_id    BIGINT REFERENCES machines(id),
			card_id       BIGINT,
			tool          TEXT NOT NULL DEFAULT '',
			step          TEXT NOT NULL DEFAULT 'request',
			url           TEXT,
			user_code     TEXT,
			awaiting_code BOOLEAN NOT NULL DEFAULT FALSE,
			pasted_code   TEXT,
			message       TEXT,
			created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
			expires_at    TIMESTAMPTZ NOT NULL DEFAULT (now() + interval '15 minutes')
		);
		ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS card_id BIGINT;
		ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS pasted_code TEXT;
		ALTER TABLE reconnect_streams ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ DEFAULT (now() + interval '15 minutes');
	`)
	return err
}

func (r *UIRepo) ListUIReconnects(ctx context.Context, ownerUserID int64) ([]ports.UIReconnectRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, machine_id, tool, step, url, user_code, awaiting_code, message, created_at, expires_at
		FROM reconnect_streams
		WHERE owner_user_id = $1
		ORDER BY created_at DESC
		LIMIT 50
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list reconnects: %w", err)
	}
	defer rows.Close()
	items := make([]ports.UIReconnectRow, 0)
	for rows.Next() {
		var row ports.UIReconnectRow
		if err := rows.Scan(&row.ID, &row.MachineID, &row.Tool, &row.Step, &row.URL, &row.UserCode, &row.AwaitingCode, &row.Message, &row.CreatedAt, &row.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan reconnect: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reconnects: %w", err)
	}
	return items, nil
}

func (r *UIRepo) ListOwnedHandoffIDs(ctx context.Context, handoffIDs []int64, viewerUserID int64) (map[int64]bool, error) {
	own := make(map[int64]bool, len(handoffIDs))
	rows, err := r.q(ctx).Query(ctx, `
			SELECT h.id
			FROM handoffs h
			JOIN agents a ON a.id = h.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE h.id = ANY($1::bigint[]) AND (h.owner_user_id = $2 OR m.owner_user_id = $2)
		`, handoffIDs, viewerUserID)
	if err != nil {
		return own, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			own[id] = true
		}
	}
	return own, nil
}

func (r *UIRepo) GetUIHandoffNote(ctx context.Context, handoffID, viewerUserID int64) (ports.UIHandoffNoteRow, error) {
	var (
		row   ports.UIHandoffNoteRow
		state string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT h.session_id, h.state, h.handoff_note, h.deposited_at
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE h.id = $1 AND (h.owner_user_id = $2 OR m.owner_user_id = $2)
	`, handoffID, viewerUserID).Scan(&row.SessionID, &state, &row.Note, &row.DepositedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.UIHandoffNoteRow{}, domain.ErrNotFound
		}
		return ports.UIHandoffNoteRow{}, fmt.Errorf("read handoff note %d: %w", handoffID, err)
	}
	row.State = domain.HandoffState(state)
	return row, nil
}

func (r *UIRepo) UpdateUISessionRole(ctx context.Context, sessionID, ownerUserID int64, role string) (string, error) {
	var code string
	err := r.q(ctx).QueryRow(ctx, `
		UPDATE sessions s
		SET role = $1
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $2 AND s.agent_id = a.id AND m.owner_user_id = $3
		RETURNING s.code
	`, role, sessionID, ownerUserID).Scan(&code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("update session role %d: %w", sessionID, err)
	}
	return code, nil
}

func (r *UIRepo) EnsureHumanAgent(ctx context.Context, userID int64, userLogin string) (int64, string, error) {
	var (
		agentID   int64
		agentName string
		machName  string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT a.id, a.name, m.name
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE a.user_id = $1 AND a.agent_type = 'human'
		ORDER BY a.id ASC
		LIMIT 1
	`, userID).Scan(&agentID, &agentName, &machName)
	if err == nil {
		return agentID, agentName + "@" + machName, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, "", fmt.Errorf("lookup human agent: %w", err)
	}

	// Ensure an interface machine exists for the user, then create their human agent row.
	var machID int64
	err = r.q(ctx).QueryRow(ctx, `
		SELECT id, name FROM machines
		WHERE owner_user_id = $1 AND is_interface = TRUE AND retired_at IS NULL
		ORDER BY id ASC
		LIMIT 1
	`, userID).Scan(&machID, &machName)
	if errors.Is(err, pgx.ErrNoRows) {
		machName = "agora"
		err = r.q(ctx).QueryRow(ctx, `
			INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface)
			VALUES ($1, $2, 'application', TRUE, TRUE)
			ON CONFLICT (owner_user_id, name) DO UPDATE SET is_interface = TRUE
			RETURNING id, name
		`, userID, machName).Scan(&machID, &machName)
	}
	if err != nil {
		return 0, "", fmt.Errorf("ensure interface machine: %w", err)
	}

	name := strings.ToLower(strings.TrimSpace(userLogin))
	if len(name) < 2 {
		name = "human"
	}
	err = r.q(ctx).QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, user_id)
		VALUES ($1, 'human', $2, '', $3)
		ON CONFLICT (machine_id, name) DO UPDATE
		SET last_seen_at = now(),
		    user_id = COALESCE(agents.user_id, EXCLUDED.user_id)
		RETURNING id, name
	`, machID, name, userID).Scan(&agentID, &agentName)
	if err != nil {
		return 0, "", fmt.Errorf("ensure human agent: %w", err)
	}
	return agentID, agentName + "@" + machName, nil
}
