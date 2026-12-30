package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) UpsertMachineAccountAccess(ctx context.Context, access domain.MachineAccountAccess) error {
	_, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO machine_account_access (
			machine_id, tool_account_id, state, reason_code, source, local_conflict, local_conflict_source, detail, checked_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (machine_id, tool_account_id) DO UPDATE
		SET state = EXCLUDED.state,
		    reason_code = EXCLUDED.reason_code,
		    source = EXCLUDED.source,
		    local_conflict = EXCLUDED.local_conflict,
		    local_conflict_source = EXCLUDED.local_conflict_source,
		    detail = EXCLUDED.detail,
		    checked_at = EXCLUDED.checked_at
	`, access.MachineID, access.ToolAccountID, string(access.State), nullableText(string(access.ReasonCode)),
		nullableText(string(access.Source)), access.LocalConflict, nullableText(string(access.LocalConflictSource)),
		nullableText(access.Detail), access.CheckedAt)
	if err != nil {
		return fmt.Errorf("upsert access of account %d on machine %d: %w", access.ToolAccountID, access.MachineID, err)
	}
	return nil
}

// FindMachineAccountAccess returns nil when the machine never reported the account.
func (r *OrchestrationRepo) FindMachineAccountAccess(ctx context.Context, machineID, toolAccountID int64) (*domain.MachineAccountAccess, error) {
	access := domain.MachineAccountAccess{MachineID: machineID, ToolAccountID: toolAccountID}
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT state, COALESCE(reason_code, ''), COALESCE(source, ''), local_conflict,
		       COALESCE(local_conflict_source, ''), COALESCE(detail, ''), checked_at
		FROM machine_account_access
		WHERE machine_id = $1 AND tool_account_id = $2
	`, machineID, toolAccountID).Scan(&access.State, &access.ReasonCode, &access.Source, &access.LocalConflict,
		&access.LocalConflictSource, &access.Detail, &access.CheckedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read access of account %d on machine %d: %w", toolAccountID, machineID, err)
	}
	return &access, nil
}

// unmeasuredManagedAccounts lists the accounts Odea linked itself to an installation
// and whose models no connector has measured yet, with the installation's tool.
func unmeasuredManagedAccounts(ctx context.Context, querier Querier, installationID int64) (string, []domain.ToolAccount, error) {
	rows, err := querier.Query(ctx, `
		SELECT i.tool, ta.id, ta.provider, ta.type, ta.key, ta.billing_tier, COALESCE(ta.billing_tier_override, ''),
		       COALESCE(ta.access_mode, ''), COALESCE(ta.credential_custody, '')
		FROM installation_accounts ia
		JOIN installations i ON i.id = ia.installation_id
		JOIN tool_accounts ta ON ta.id = ia.tool_account_id
		WHERE ia.installation_id = $1 AND ia.binding_origin = 'odea_managed' AND ta.ended_at IS NULL
		  AND (ia.models IS NULL OR ia.measured_at IS NULL)
	`, installationID)
	if err != nil {
		return "", nil, fmt.Errorf("list managed accounts of installation %d: %w", installationID, err)
	}
	defer rows.Close()
	tool := ""
	var accounts []domain.ToolAccount
	for rows.Next() {
		var acc domain.ToolAccount
		if err := rows.Scan(&tool, &acc.ID, &acc.Provider, &acc.Type, &acc.Key, &acc.BillingTier, &acc.BillingTierOverride,
			&acc.AccessMode, &acc.CredentialCustody); err != nil {
			return "", nil, fmt.Errorf("scan managed account of installation %d: %w", installationID, err)
		}
		accounts = append(accounts, acc)
	}
	if err := rows.Err(); err != nil {
		return "", nil, fmt.Errorf("iterate managed accounts of installation %d: %w", installationID, err)
	}
	return tool, accounts, nil
}

// fillManagedAccountModels gives them the models of the server catalog.
func fillManagedAccountModels(ctx context.Context, querier Querier, installationID int64) error {
	tool, accounts, err := unmeasuredManagedAccounts(ctx, querier, installationID)
	if err != nil || len(accounts) == 0 {
		return err
	}
	ids := make([]int64, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	allowances, err := loadAllowancesByAccountIDs(ctx, querier, ids)
	if err != nil {
		return err
	}
	for _, acc := range accounts {
		acc.Allowances = allowances[acc.ID]
		models := domain.ActiveModelCatalog().CatalogModelsForAccount(tool, acc)
		if len(models) == 0 {
			continue
		}
		encoded, err := json.Marshal(models)
		if err != nil {
			return fmt.Errorf("encode catalog models of account %d: %w", acc.ID, err)
		}
		if _, err := querier.Exec(ctx, `
			UPDATE installation_accounts SET models = $3
			WHERE installation_id = $1 AND tool_account_id = $2
		`, installationID, acc.ID, encoded); err != nil {
			return fmt.Errorf("fill catalog models of account %d: %w", acc.ID, err)
		}
	}
	return nil
}
