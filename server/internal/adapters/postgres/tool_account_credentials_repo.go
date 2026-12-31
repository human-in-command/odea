package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.ToolAccountCredentialRepository = (*UIRepo)(nil)

type credentialAuditDetails struct {
	Provider        string                   `json:"provider"`
	Label           string                   `json:"label"`
	PreviousCustody domain.CredentialCustody `json:"previous_custody"`
	Fingerprint     string                   `json:"fingerprint,omitempty"`
}

func (r *UIRepo) CreateManagedToolAccount(ctx context.Context, acc domain.ToolAccount, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	var status domain.ManagedCredentialStatus
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		acc.OwnerUserID = write.OwnerUserID
		if err := querier.QueryRow(txCtx, `
			INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key, access_mode, credential_custody, credential_state)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`, acc.OwnerUserID, acc.Provider, acc.Label, acc.Type, string(acc.BillingTier), acc.Key,
			string(acc.AccessMode), string(acc.CredentialCustody), string(acc.CredentialState)).Scan(&acc.ID); err != nil {
			return fmt.Errorf("create managed tool account: %w", err)
		}
		if acc.ManualOnly {
			if _, err := querier.Exec(txCtx, seedManualOnlySQL, acc.ID, write.DecidedAt); err != nil {
				return fmt.Errorf("seed manual_only of account %d: %w", acc.ID, err)
			}
		}
		var err error
		status, err = r.storeSealedCredential(txCtx, acc, write)
		return err
	})
	return status, err
}

func (r *UIRepo) StoreToolAccountCredential(ctx context.Context, accountID int64, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	var status domain.ManagedCredentialStatus
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		acc, err := lockOwnedToolAccount(txCtx, r.q(txCtx), accountID, write.OwnerUserID)
		if err != nil {
			return err
		}
		if ref := domain.CheckCredentialEntrusted(acc); ref != nil {
			return ref
		}
		status, err = r.storeSealedCredential(txCtx, acc, write)
		return err
	})
	return status, err
}

func (r *UIRepo) RemoveToolAccountCredential(ctx context.Context, accountID int64, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	var status domain.ManagedCredentialStatus
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		acc, err := lockOwnedToolAccount(txCtx, querier, accountID, write.OwnerUserID)
		if err != nil {
			return err
		}
		if ref := domain.CheckCredentialRemovable(acc); ref != nil {
			return ref
		}
		if err := eraseToolAccountCredential(txCtx, querier, accountID); err != nil {
			return err
		}
		status = domain.ManagedCredentialStatus{
			AccountID: accountID, Custody: domain.CredentialCustodyOdeaManaged, State: domain.CredentialStateAbsent, UpdatedAt: &write.DecidedAt,
		}
		return r.recordCredentialChange(txCtx, acc, status, write, "tool_account.credential_removed")
	})
	return status, err
}

func lockOwnedToolAccount(ctx context.Context, querier Querier, accountID, ownerUserID int64) (domain.ToolAccount, error) {
	var acc domain.ToolAccount
	err := querier.QueryRow(ctx, `
		SELECT id, owner_user_id, provider, label, type, key,
		       COALESCE(access_mode, ''), COALESCE(credential_custody, ''), COALESCE(credential_state, '')
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
		FOR UPDATE
	`, accountID, ownerUserID).Scan(&acc.ID, &acc.OwnerUserID, &acc.Provider, &acc.Label, &acc.Type, &acc.Key,
		&acc.AccessMode, &acc.CredentialCustody, &acc.CredentialState)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ToolAccount{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.ToolAccount{}, fmt.Errorf("lock tool account %d: %w", accountID, err)
	}
	return domain.WithSubscriptionAccess(acc), nil
}

func (r *UIRepo) storeSealedCredential(ctx context.Context, acc domain.ToolAccount, write uiports.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error) {
	sealed, err := write.Seal(acc)
	if err != nil {
		return domain.ManagedCredentialStatus{}, fmt.Errorf("seal credential of account %d: %w", acc.ID, err)
	}
	if _, err := r.q(ctx).Exec(ctx, `
		INSERT INTO tool_account_credentials (tool_account_id, ciphertext, nonce, key_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tool_account_id) DO UPDATE
		SET ciphertext = EXCLUDED.ciphertext, nonce = EXCLUDED.nonce, key_id = EXCLUDED.key_id
	`, acc.ID, sealed.Envelope.Ciphertext, sealed.Envelope.Nonce, sealed.Envelope.KeyID); err != nil {
		return domain.ManagedCredentialStatus{}, fmt.Errorf("store credential of account %d: %w", acc.ID, err)
	}
	status := domain.ManagedCredentialStatus{
		AccountID: acc.ID, Custody: domain.CredentialCustodyOdeaManaged, State: domain.CredentialStateUnverified,
		Fingerprint: sealed.Fingerprint, UpdatedAt: &write.DecidedAt,
	}
	return status, r.recordCredentialChange(ctx, acc, status, write, "tool_account.credential_stored")
}

func (r *UIRepo) recordCredentialChange(ctx context.Context, acc domain.ToolAccount, status domain.ManagedCredentialStatus, write uiports.ToolAccountCredentialWrite, action string) error {
	if _, err := r.q(ctx).Exec(ctx, `
		UPDATE tool_accounts
		SET access_mode = $2, credential_custody = $3, credential_state = $4, credential_fingerprint = $5, credential_updated_at = $6
		WHERE id = $1
	`, acc.ID, string(acc.AccessMode), string(status.Custody), string(status.State), nullableText(status.Fingerprint), status.UpdatedAt); err != nil {
		return fmt.Errorf("update credential state of account %d: %w", acc.ID, err)
	}
	if err := NewOrchestrationRepo(r.pool).linkManagedAccounts(ctx, acc.OwnerUserID, 0); err != nil {
		return err
	}
	details, err := json.Marshal(credentialAuditDetails{
		Provider: acc.Provider, Label: acc.Label, PreviousCustody: acc.CredentialCustody, Fingerprint: status.Fingerprint,
	})
	if err != nil {
		return fmt.Errorf("encode credential audit of account %d: %w", acc.ID, err)
	}
	if _, err := r.q(ctx).Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		VALUES ($1, 'user', $2, $3, 'tool_account', $4, $5)
	`, write.DecidedAt, acc.OwnerUserID, action, acc.ID, details); err != nil {
		return fmt.Errorf("audit credential of account %d: %w", acc.ID, err)
	}
	return nil
}

func eraseToolAccountCredential(ctx context.Context, querier Querier, accountID int64) error {
	if _, err := querier.Exec(ctx, `DELETE FROM tool_account_credentials WHERE tool_account_id = $1`, accountID); err != nil {
		return fmt.Errorf("erase credential of account %d: %w", accountID, err)
	}
	return nil
}
