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

var (
	_ uiports.ToolAccountActionsRepository     = (*UIRepo)(nil)
	_ uiports.ToolAccountPreferencesRepository = (*UIRepo)(nil)
)

func (r *UIRepo) GetToolAccountKeyAndProvider(ctx context.Context, accountID, ownerUserID int64) (string, string, error) {
	var key, provider string
	err := r.q(ctx).QueryRow(ctx, `
		SELECT key, provider
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
	`, accountID, ownerUserID).Scan(&key, &provider)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", domain.ErrNotFound
		}
		return "", "", fmt.Errorf("get tool account key and provider %d: %w", accountID, err)
	}
	return key, provider, nil
}

func (r *UIRepo) GetToolAccountProvider(ctx context.Context, accountID, ownerUserID int64) (string, error) {
	var provider string
	err := r.q(ctx).QueryRow(ctx, `
		SELECT provider
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
	`, accountID, ownerUserID).Scan(&provider)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("get tool account provider %d: %w", accountID, err)
	}
	return provider, nil
}

func (r *UIRepo) resolveAttachMachineName(ctx context.Context, q Querier, params uiports.AttachToolAccountParams, sourceCaps []byte) string {
	var instMach string
	if err := q.QueryRow(ctx, `
		SELECT m.name
		FROM installation_accounts ia
		JOIN installations i ON i.id = ia.installation_id
		JOIN machines m ON m.id = i.machine_id
		WHERE ia.tool_account_id = $1 AND m.owner_user_id = $2
		ORDER BY ia.is_default DESC, i.id ASC
		LIMIT 1
	`, params.SourceAccountID, params.OwnerUserID).Scan(&instMach); err == nil && strings.TrimSpace(instMach) != "" {
		return strings.TrimSpace(instMach)
	}
	if m := firstDeclaredMachine(sourceCaps); m != "" {
		return m
	}
	if _, local := domain.AccountKeyLocality(params.SourceKey, nil, ""); local != nil {
		return *local
	}
	return "ui"
}

func (r *UIRepo) AttachToolAccountAlias(ctx context.Context, params uiports.AttachToolAccountParams) (string, error) {
	var machineName string
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		var sourceCaps, targetCaps []byte
		var source domain.ToolAccount
		if err := q.QueryRow(txCtx, `
			SELECT capabilities, COALESCE(credential_custody, ''), COALESCE(credential_state, '')
			FROM tool_accounts WHERE id = $1 AND owner_user_id = $2 FOR UPDATE
		`, params.SourceAccountID, params.OwnerUserID).Scan(&sourceCaps, &source.CredentialCustody, &source.CredentialState); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("load source tool account %d capabilities: %w", params.SourceAccountID, err)
		}
		if ref := domain.CheckManagedAccountMerge(source); ref != nil {
			return ref
		}
		if err := q.QueryRow(txCtx, `SELECT capabilities FROM tool_accounts WHERE id = $1 AND owner_user_id = $2`,
			params.TargetAccountID, params.OwnerUserID).Scan(&targetCaps); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("load target tool account %d capabilities: %w", params.TargetAccountID, err)
		}

		machineName = r.resolveAttachMachineName(txCtx, q, params, sourceCaps)
		if _, err := q.Exec(txCtx, `
			INSERT INTO tool_account_aliases (owner_user_id, key, tool_account_id, machine, set_at, set_by_user, origin)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (owner_user_id, key) DO UPDATE
			SET tool_account_id = EXCLUDED.tool_account_id,
			    machine = EXCLUDED.machine,
			    set_at = EXCLUDED.set_at,
			    set_by_user = EXCLUDED.set_by_user,
			    origin = EXCLUDED.origin
		`, params.OwnerUserID, params.SourceKey, params.TargetAccountID, machineName, params.SetAt, params.SetByUser, domain.AliasOriginUser); err != nil {
			return fmt.Errorf("attach tool account: %w", err)
		}
		if mergedCaps := domain.MergeAccountMachineCapabilities(targetCaps, sourceCaps); len(mergedCaps) > 0 && string(mergedCaps) != string(targetCaps) {
			if _, err := q.Exec(txCtx, `UPDATE tool_accounts SET capabilities = $1 WHERE id = $2 AND owner_user_id = $3`,
				mergedCaps, params.TargetAccountID, params.OwnerUserID); err != nil {
				return fmt.Errorf("merge account machine capabilities: %w", err)
			}
		}
		if _, err := foldAccountRows(txCtx, q, params.OwnerUserID, params.SourceAccountID, params.TargetAccountID); err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE tool_account_aliases
			SET tool_account_id = $2
			WHERE owner_user_id = $1 AND tool_account_id = $3
		`, params.OwnerUserID, params.TargetAccountID, params.SourceAccountID); err != nil {
			return fmt.Errorf("repoint chained tool account aliases: %w", err)
		}
		return deleteFoldedAccount(txCtx, q, params.OwnerUserID, params.SourceAccountID)
	})
	if err != nil {
		return "", err
	}
	return machineName, nil
}

func (r *UIRepo) DetachToolAccountAlias(ctx context.Context, ownerUserID, accountID int64, machine string) error {
	return NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if _, err := q.Exec(txCtx, `
			DELETE FROM tool_account_aliases
			WHERE owner_user_id = $1 AND tool_account_id = $2 AND machine = $3
		`, ownerUserID, accountID, machine); err != nil {
			return fmt.Errorf("detach tool account: %w", err)
		}
		var stillBound bool
		if err := q.QueryRow(txCtx, `
			SELECT EXISTS (
				SELECT 1 FROM installation_accounts ia
				JOIN installations i ON i.id = ia.installation_id
				JOIN machines m ON m.id = i.machine_id
				WHERE m.owner_user_id = $1 AND m.name = $3
				  AND ia.tool_account_id = $2
			) OR EXISTS (
				SELECT 1 FROM tool_account_aliases
				WHERE owner_user_id = $1 AND tool_account_id = $2 AND machine = $3
			)
		`, ownerUserID, accountID, machine).Scan(&stillBound); err == nil && !stillBound {
			var caps []byte
			if err := q.QueryRow(txCtx, `SELECT capabilities FROM tool_accounts WHERE id = $1 AND owner_user_id = $2`,
				accountID, ownerUserID).Scan(&caps); err == nil {
				if nextCaps := domain.RemoveMachineFromAccountCapabilities(caps, machine); string(nextCaps) != string(caps) {
					if _, err := q.Exec(txCtx, `UPDATE tool_accounts SET capabilities = $1 WHERE id = $2 AND owner_user_id = $3`,
						nextCaps, accountID, ownerUserID); err != nil {
						return fmt.Errorf("prune detached machine capabilities: %w", err)
					}
				}
			}
		}
		return nil
	})
}

func (r *UIRepo) SetToolAccountChoice(ctx context.Context, accountID int64, kind, state string, decidedAt time.Time, decidedBy string) error {
	_, err := r.q(ctx).Exec(ctx, `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tool_account_id, kind)
		DO UPDATE SET state = EXCLUDED.state, decided_at = EXCLUDED.decided_at, decided_by = EXCLUDED.decided_by
	`, accountID, kind, state, decidedAt, decidedBy)
	if err != nil {
		return fmt.Errorf("set tool account %s: %w", kind, err)
	}
	return nil
}

func (r *UIRepo) GetToolAccountCandidate(ctx context.Context, accountID, ownerUserID int64) (domain.ToolAccount, error) {
	var candidate domain.ToolAccount
	err := r.q(ctx).QueryRow(ctx, `
		SELECT id, owner_user_id, provider, label, type, key, COALESCE(preferred_tool, '')
		FROM tool_accounts
		WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
	`, accountID, ownerUserID).Scan(
		&candidate.ID,
		&candidate.OwnerUserID,
		&candidate.Provider,
		&candidate.Label,
		&candidate.Type,
		&candidate.Key,
		&candidate.PreferredTool,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ToolAccount{}, domain.ErrNotFound
		}
		return domain.ToolAccount{}, fmt.Errorf("get tool account candidate %d: %w", accountID, err)
	}
	return candidate, nil
}

func (r *UIRepo) ListParallelToolAccounts(ctx context.Context, ownerUserID, excludeAccountID int64, normTool string) ([]domain.ToolAccount, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT ta.id, ta.provider, ta.label, ta.key
		FROM tool_accounts ta
		WHERE ta.owner_user_id = $1
		  AND ta.ended_at IS NULL
		  AND ta.id <> $2
		  AND (
		    lower(COALESCE(ta.preferred_tool, '')) = lower($3)
		    OR EXISTS (
		      SELECT 1
		      FROM installation_accounts ia
		      JOIN installations i ON i.id = ia.installation_id
		      JOIN machines m ON m.id = i.machine_id
		      WHERE ia.tool_account_id = ta.id
		        AND m.owner_user_id = $1
		        AND m.retired_at IS NULL
		        AND lower(i.tool) = lower($3)
		    )
		  )
		ORDER BY ta.id ASC
	`, ownerUserID, excludeAccountID, normTool)
	if err != nil {
		return nil, fmt.Errorf("check parallel accounts for tool %q: %w", normTool, err)
	}
	defer rows.Close()

	var existing []domain.ToolAccount
	for rows.Next() {
		var acc domain.ToolAccount
		if err := rows.Scan(&acc.ID, &acc.Provider, &acc.Label, &acc.Key); err != nil {
			return nil, fmt.Errorf("scan parallel tool account: %w", err)
		}
		existing = append(existing, acc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate parallel tool accounts: %w", err)
	}
	return existing, nil
}

func (r *UIRepo) UpdateToolAccountPreferredTool(ctx context.Context, accountID, ownerUserID int64, preferredTool string) error {
	var prefParam any
	if preferredTool != "" {
		prefParam = preferredTool
	}
	_, err := r.q(ctx).Exec(ctx, `
		UPDATE tool_accounts
		SET preferred_tool = $1
		WHERE id = $2 AND owner_user_id = $3 AND ended_at IS NULL
	`, prefParam, accountID, ownerUserID)
	if err != nil {
		return fmt.Errorf("set tool account preferred_tool: %w", err)
	}
	return nil
}

func (r *UIRepo) ListToolAccountConnectedTools(ctx context.Context, accountID, ownerUserID int64) ([]string, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT i.tool
		FROM installation_accounts ia
		JOIN installations i ON i.id = ia.installation_id
		JOIN machines m ON m.id = i.machine_id
		WHERE m.owner_user_id = $1
		  AND m.retired_at IS NULL
		  AND ia.tool_account_id = $2
		ORDER BY i.tool ASC
	`, ownerUserID, accountID)
	if err != nil {
		return nil, fmt.Errorf("list connected tools for account %d: %w", accountID, err)
	}
	defer rows.Close()

	var tools []string
	for rows.Next() {
		var tool string
		if err := rows.Scan(&tool); err != nil {
			return nil, fmt.Errorf("scan connected tool for account %d: %w", accountID, err)
		}
		tools = append(tools, tool)
	}
	return tools, rows.Err()
}

func (r *UIRepo) UpdateToolAccountPromptCacheTTL(ctx context.Context, accountID, ownerUserID int64, ttl string) error {
	var ttlParam any
	if ttl != "" {
		ttlParam = ttl
	}
	_, err := r.q(ctx).Exec(ctx, `
		UPDATE tool_accounts
		SET prompt_cache_ttl = $1
		WHERE id = $2 AND owner_user_id = $3 AND ended_at IS NULL
	`, ttlParam, accountID, ownerUserID)
	if err != nil {
		return fmt.Errorf("set tool account prompt_cache_ttl: %w", err)
	}
	return nil
}

func (r *UIRepo) SetToolAccountKeyTerms(ctx context.Context, accountID, ownerUserID int64, terms domain.KeyTerms) error {
	_, err := r.q(ctx).Exec(ctx, `
		UPDATE tool_accounts
		SET unused_credit = $1, at_zero = $2,
		    credit_per_month_usd = CASE WHEN $5::double precision IS NULL THEN credit_per_month_usd ELSE NULLIF($5, 0) END,
		    credit_renews_on = CASE WHEN $6::text IS NULL THEN credit_renews_on ELSE NULLIF($6, '')::date END
		WHERE id = $3 AND owner_user_id = $4 AND ended_at IS NULL
	`, nullableText(string(terms.UnusedCredit)), nullableText(string(terms.AtZero)), accountID, ownerUserID,
		terms.CreditPerMonthUSD, terms.CreditRenewsOn)
	if err != nil {
		return fmt.Errorf("set tool account key terms: %w", err)
	}
	return nil
}

func (r *UIRepo) SetToolAccountBillingTier(ctx context.Context, params uiports.SetToolAccountBillingTierParams) (uiports.SetToolAccountBillingTierResult, error) {
	var res uiports.SetToolAccountBillingTierResult
	err := NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		var (
			provider, label, accType, detectedRaw string
			prevOverride                          *string
		)
		err := r.q(txCtx).QueryRow(txCtx, `
			SELECT provider, label, type, billing_tier, billing_tier_override
			FROM tool_accounts
			WHERE id = $1 AND owner_user_id = $2 AND ended_at IS NULL
		`, params.AccountID, params.OwnerUserID).Scan(&provider, &label, &accType, &detectedRaw, &prevOverride)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("load tool account for billing_tier_override: %w", err)
		}

		if ref := domain.CheckBillingTierOverride(domain.BillingTier(detectedRaw), accType, params.NextOverride); ref != nil {
			return ref
		}

		var (
			overrideParam   any
			overrideAtParam any
			overrideAtPtr   *time.Time
		)
		if params.NextOverride != "" {
			overrideParam = string(params.NextOverride)
			overrideAtParam = params.Now
			overrideAt := params.Now
			overrideAtPtr = &overrideAt
		}
		if _, err := r.q(txCtx).Exec(txCtx, `
			UPDATE tool_accounts
			SET billing_tier_override = $1,
			    billing_tier_override_at = $2
			WHERE id = $3 AND owner_user_id = $4
		`, overrideParam, overrideAtParam, params.AccountID, params.OwnerUserID); err != nil {
			return fmt.Errorf("update tool account billing_tier_override: %w", err)
		}

		detected := domain.NormalizeBillingTier(domain.BillingTier(detectedRaw), accType)
		effective := domain.EffectiveBillingTier(detected, params.NextOverride)

		if err := r.insertBillingTierAuditLog(txCtx, params, provider, label, detected, prevOverride, effective); err != nil {
			return err
		}

		res = uiports.SetToolAccountBillingTierResult{
			AccountID:     params.AccountID,
			DetectedTier:  detected,
			Override:      params.NextOverride,
			EffectiveTier: effective,
			OverrideAt:    overrideAtPtr,
		}
		return nil
	})
	return res, err
}

func (r *UIRepo) insertBillingTierAuditLog(
	ctx context.Context,
	params uiports.SetToolAccountBillingTierParams,
	provider, label string,
	detected domain.BillingTier,
	prevOverride *string,
	effective domain.BillingTier,
) error {
	var previous, override *string
	if prevOverride != nil && strings.TrimSpace(*prevOverride) != "" {
		previous = prevOverride
	}
	if params.NextOverride != "" {
		next := string(params.NextOverride)
		override = &next
	}
	rawDetails, err := json.Marshal(billingOverrideDetails{
		DetectedTier: string(detected), EffectiveTier: string(effective), Label: label,
		Override: override, Previous: previous, Provider: provider,
	})
	if err != nil {
		return fmt.Errorf("marshal audit details: %w", err)
	}
	actorKind := "system"
	var actorUserID *int64
	if params.OwnerUserID > 0 {
		actorKind = "user"
		uid := params.OwnerUserID
		actorUserID = &uid
	}
	if _, err := r.q(ctx).Exec(ctx, `
		INSERT INTO audit_log (at, actor_kind, actor_user_id, action, object_type, object_id, details)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, params.Now, actorKind, actorUserID, "tool_account.billing_tier_override", "tool_account", &params.AccountID, rawDetails); err != nil {
		return fmt.Errorf("audit tool account billing_tier_override: %w", err)
	}
	return nil
}

func (r *UIRepo) SetToolAccountSuspendedChoice(ctx context.Context, params uiports.SetToolAccountSuspendedParams) error {
	_, err := r.q(ctx).Exec(ctx, `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by, switches_sessions)
		SELECT ta.id, 'suspended', $3::text, $4, $5, ($3::text = 'confirmed')
		FROM tool_accounts ta
		WHERE ta.id = $2 AND ta.owner_user_id = $1 AND ta.ended_at IS NULL
		ON CONFLICT (tool_account_id, kind)
		DO UPDATE SET state = EXCLUDED.state, decided_at = EXCLUDED.decided_at, decided_by = EXCLUDED.decided_by,
		              switches_sessions = EXCLUDED.switches_sessions
		WHERE tool_account_choices.state <> EXCLUDED.state
	`, params.OwnerUserID, params.AccountID, params.State, params.DecidedAt, params.DecidedBy)
	if err != nil {
		return fmt.Errorf("set tool account suspended: %w", err)
	}
	return nil
}
