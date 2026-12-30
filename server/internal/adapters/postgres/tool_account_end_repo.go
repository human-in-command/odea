package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (r *UIRepo) EndToolAccount(ctx context.Context, params uiports.EndToolAccountParams) (uiports.EndToolAccountResult, error) {
	var res uiports.EndToolAccountResult
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		querier := r.q(txCtx)
		var (
			provider, label string
			existingEndedAt *time.Time
		)
		err := querier.QueryRow(txCtx, `
			SELECT provider, label, ended_at
			FROM tool_accounts
			WHERE id = $1 AND owner_user_id = $2
			FOR UPDATE
		`, params.AccountID, params.OwnerUserID).Scan(&provider, &label, &existingEndedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("load tool account %d to end: %w", params.AccountID, err)
		}
		if existingEndedAt != nil {
			res = uiports.EndToolAccountResult{AccountID: params.AccountID, EndedAt: existingEndedAt.UTC()}
			return nil
		}
		endedAt := params.EndedAt.UTC()
		endedBy := strings.TrimSpace(params.EndedBy)
		if endedBy == "" {
			endedBy = "operator"
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE tool_accounts
			SET ended_at = $1, ended_by = $2,
			    credential_state = CASE WHEN credential_custody = 'odea_managed' THEN 'absent' ELSE credential_state END,
			    credential_fingerprint = CASE WHEN credential_custody = 'odea_managed' THEN NULL ELSE credential_fingerprint END
			WHERE id = $3 AND owner_user_id = $4
		`, endedAt, endedBy, params.AccountID, params.OwnerUserID); err != nil {
			return fmt.Errorf("end tool account %d: %w", params.AccountID, err)
		}
		if err := eraseToolAccountCredential(txCtx, querier, params.AccountID); err != nil {
			return err
		}
		if _, err := querier.Exec(txCtx, `DELETE FROM installation_accounts WHERE tool_account_id = $1`, params.AccountID); err != nil {
			return fmt.Errorf("unlink installation accounts for ended account %d: %w", params.AccountID, err)
		}
		rawDetails, err := json.Marshal(struct {
			Provider string `json:"provider"`
			Label    string `json:"label"`
		}{Provider: provider, Label: label})
		if err != nil {
			return fmt.Errorf("marshal end audit details: %w", err)
		}
		var actorUserID *int64
		actorKind := "system"
		if params.OwnerUserID > 0 {
			actorKind = "user"
			uid := params.OwnerUserID
			actorUserID = &uid
		}
		if _, err := querier.Exec(txCtx, `
			INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
			VALUES ($1, $2, $3, 'tool_account.ended', 'tool_account', $4, $5)
		`, endedAt, actorKind, actorUserID, &params.AccountID, rawDetails); err != nil {
			return fmt.Errorf("audit tool account end %d: %w", params.AccountID, err)
		}
		res = uiports.EndToolAccountResult{AccountID: params.AccountID, EndedAt: endedAt}
		return nil
	})
	return res, err
}
