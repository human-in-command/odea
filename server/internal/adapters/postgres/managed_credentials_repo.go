package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

var _ orchestrationports.ManagedCredentialRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) FindToolAccountCredential(ctx context.Context, ownerUserID, accountID int64) (domain.LeasableCredential, error) {
	var out domain.LeasableCredential
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT c.ciphertext, c.nonce, c.key_id, COALESCE(ta.credential_fingerprint, '')
		FROM tool_account_credentials c
		JOIN tool_accounts ta ON ta.id = c.tool_account_id
		WHERE ta.id = $1 AND ta.owner_user_id = $2 AND ta.ended_at IS NULL AND ta.credential_custody = 'odea_managed'
	`, accountID, ownerUserID).Scan(&out.Envelope.Ciphertext, &out.Envelope.Nonce, &out.Envelope.KeyID, &out.Fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LeasableCredential{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.LeasableCredential{}, fmt.Errorf("read credential of account %d: %w", accountID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) RecordCredentialState(ctx context.Context, accountID int64, fingerprint string, state domain.CredentialState) error {
	if strings.TrimSpace(fingerprint) == "" {
		return nil
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE tool_accounts
		SET credential_state = $3
		WHERE id = $1 AND credential_fingerprint = $2 AND credential_custody = 'odea_managed'
		  AND credential_state NOT IN ('absent', $3)
	`, accountID, fingerprint, string(state)); err != nil {
		return fmt.Errorf("record credential state of account %d: %w", accountID, err)
	}
	return nil
}

func (r *OrchestrationRepo) LastCredentialProbeAt(ctx context.Context, accountID int64) (*time.Time, error) {
	var last *time.Time
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT MAX(a.requested_at)
		FROM actions a
		JOIN tool_accounts ta ON ta.id = a.target_tool_account_id
		WHERE a.target_tool_account_id = $1 AND a.type = '`+apiv3.ActionAccountCredentialProbe+`'
		  AND a.requested_at >= COALESCE(ta.credential_updated_at, '-infinity'::timestamptz)
	`, accountID).Scan(&last); err != nil {
		return nil, fmt.Errorf("read last credential probe of account %d: %w", accountID, err)
	}
	return utcTimePtr(last), nil
}

func (r *OrchestrationRepo) ListMachinesLastSeen(ctx context.Context, ownerUserID int64) ([]domain.MachineLastSeen, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT m.id, m.name,
		       (SELECT MAX(mt.last_used_at) FROM machine_tokens mt WHERE mt.machine_id = m.id AND mt.revoked_at IS NULL)
		FROM machines m
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL
		ORDER BY m.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list machines last seen of owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	var machines []domain.MachineLastSeen
	for rows.Next() {
		var machine domain.MachineLastSeen
		if err := rows.Scan(&machine.ID, &machine.Name, &machine.SeenAt); err != nil {
			return nil, fmt.Errorf("scan machine last seen of owner %d: %w", ownerUserID, err)
		}
		machines = append(machines, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machines last seen of owner %d: %w", ownerUserID, err)
	}
	return machines, nil
}

func (r *OrchestrationRepo) StoreManagedAccountModels(ctx context.Context, installationID, accountID int64, models []byte, measuredAt time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE installation_accounts
		SET models = $3, measured_at = $4
		WHERE installation_id = $1 AND tool_account_id = $2 AND binding_origin = 'odea_managed'
	`, installationID, accountID, models, measuredAt); err != nil {
		return fmt.Errorf("store models of managed account %d on installation %d: %w", accountID, installationID, err)
	}
	return nil
}
