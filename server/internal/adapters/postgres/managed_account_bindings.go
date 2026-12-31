package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) relinkManagedAccounts(ctx context.Context, installationID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	var ownerUserID int64
	err := querier.QueryRow(ctx, `
		SELECT m.owner_user_id
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		WHERE i.id = $1 AND EXISTS (
			SELECT 1 FROM tool_accounts ta
			WHERE ta.owner_user_id = m.owner_user_id AND ta.credential_custody = 'odea_managed' AND ta.ended_at IS NULL
		)
	`, installationID).Scan(&ownerUserID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read owner of installation %d: %w", installationID, err)
	}
	if err == nil {
		if err := r.linkManagedAccounts(ctx, ownerUserID, installationID); err != nil {
			return err
		}
	}
	return fillManagedAccountModels(ctx, querier, installationID)
}

func (r *OrchestrationRepo) linkManagedAccounts(ctx context.Context, ownerUserID, onlyInstallationID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	accounts, err := listManagedAccounts(ctx, querier, ownerUserID)
	if err != nil || len(accounts) == 0 {
		return err
	}
	installations, err := listLinkableInstallations(ctx, querier, ownerUserID, onlyInstallationID)
	if err != nil {
		return err
	}
	scope := make([]int64, 0, len(installations))
	machineIDs := make([]int64, 0, len(installations))
	for _, inst := range installations {
		scope = append(scope, inst.ID)
		machineIDs = append(machineIDs, inst.MachineID)
	}
	choices, err := r.ListInventoryChoicesByMachines(ctx, machineIDs)
	if err != nil {
		return err
	}
	for _, acc := range accounts {
		linked := domain.ManagedAccountInstallations(acc, installations, choices)
		if err := replaceManagedLinks(ctx, querier, acc.ID, scope, linked); err != nil {
			return err
		}
	}
	if onlyInstallationID > 0 {
		return nil
	}
	for _, installationID := range scope {
		if err := fillManagedAccountModels(ctx, querier, installationID); err != nil {
			return err
		}
	}
	return nil
}

func replaceManagedLinks(ctx context.Context, querier Querier, accountID int64, scope, linked []int64) error {
	if _, err := querier.Exec(ctx, `
		DELETE FROM installation_accounts
		WHERE tool_account_id = $1 AND installation_id = ANY($2::bigint[]) AND NOT (installation_id = ANY($3::bigint[]))
	`, accountID, scope, linked); err != nil {
		return fmt.Errorf("unlink managed account %d: %w", accountID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO installation_accounts (installation_id, tool_account_id, binding_origin)
		SELECT installation_id, $1, 'odea_managed'
		FROM unnest($2::bigint[]) AS linked (installation_id)
		ORDER BY installation_id
		ON CONFLICT (installation_id, tool_account_id) DO UPDATE
		SET binding_origin = EXCLUDED.binding_origin
		WHERE installation_accounts.binding_origin <> EXCLUDED.binding_origin
	`, accountID, linked); err != nil {
		return fmt.Errorf("link managed account %d: %w", accountID, err)
	}
	return nil
}

func listManagedAccounts(ctx context.Context, querier Querier, ownerUserID int64) ([]domain.ToolAccount, error) {
	rows, err := querier.Query(ctx, `
		SELECT id, provider, type, key, capabilities, COALESCE(access_mode, ''), credential_custody, COALESCE(credential_state, '')
		FROM tool_accounts
		WHERE owner_user_id = $1 AND credential_custody = 'odea_managed' AND ended_at IS NULL
		ORDER BY id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list managed accounts of owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	var accounts []domain.ToolAccount
	for rows.Next() {
		var acc domain.ToolAccount
		if err := rows.Scan(&acc.ID, &acc.Provider, &acc.Type, &acc.Key, &acc.Capabilities,
			&acc.AccessMode, &acc.CredentialCustody, &acc.CredentialState); err != nil {
			return nil, fmt.Errorf("scan managed account of owner %d: %w", ownerUserID, err)
		}
		accounts = append(accounts, acc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate managed accounts of owner %d: %w", ownerUserID, err)
	}
	return accounts, nil
}

func listLinkableInstallations(ctx context.Context, querier Querier, ownerUserID, onlyInstallationID int64) ([]domain.Installation, error) {
	rows, err := querier.Query(ctx, `
		SELECT i.id, i.machine_id, m.name, i.tool, i.capabilities
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		WHERE m.owner_user_id = $1 AND m.retired_at IS NULL AND ($2::bigint = 0 OR i.id = $2::bigint)
		ORDER BY i.id ASC
	`, ownerUserID, onlyInstallationID)
	if err != nil {
		return nil, fmt.Errorf("list installations to link for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	var installations []domain.Installation
	for rows.Next() {
		var inst domain.Installation
		if err := rows.Scan(&inst.ID, &inst.MachineID, &inst.MachineName, &inst.Tool, &inst.Capabilities); err != nil {
			return nil, fmt.Errorf("scan installation to link for owner %d: %w", ownerUserID, err)
		}
		installations = append(installations, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate installations to link for owner %d: %w", ownerUserID, err)
	}
	return installations, nil
}
