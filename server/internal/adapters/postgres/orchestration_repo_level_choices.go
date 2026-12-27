package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// Per-level model choices storage (user_level_model_choices, #838). New small
// file: orchestration_repo_sessions.go stays under its line ceiling.

const levelChoiceRowsSQL = `(
	SELECT owner_user_id, tool, provider, ''::text AS quota_key, level_rank, model_id, updated_at
	FROM user_level_model_choices
	UNION ALL
	SELECT owner_user_id, tool, provider, quota_key, level_rank, model_id, updated_at
	FROM user_quota_level_model_choices
)`

// ListUserLevelModelChoices returns the owner's per-level model choices, ordered.
func (r *OrchestrationRepo) ListUserLevelModelChoices(ctx context.Context, ownerUserID int64) ([]domain.LevelModelChoice, error) {
	if ownerUserID <= 0 {
		return nil, nil
	}
	byOwner, err := r.ListUserLevelModelChoicesByOwners(ctx, []int64{ownerUserID})
	if err != nil {
		return nil, fmt.Errorf("list user level model choices for owner %d: %w", ownerUserID, err)
	}
	if out := byOwner[ownerUserID]; out != nil {
		return out, nil
	}
	return []domain.LevelModelChoice{}, nil
}

// UpsertUserLevelModelChoices writes the owner's per-level choices. Old
// user_level_overrides rows are untouched.
func (r *OrchestrationRepo) UpsertUserLevelModelChoices(ctx context.Context, ownerUserID int64, choices []domain.LevelModelChoice, resetKeys []orchestrationports.LevelChoiceKey, now time.Time) error {
	if ownerUserID <= 0 {
		return nil
	}
	// Provider-wide first: they must not delete this request's per-quota rows.
	for _, key := range resetKeys {
		if key.QuotaKey == "" {
			if err := r.resetProviderLevelChoice(ctx, ownerUserID, key); err != nil {
				return err
			}
		}
	}
	for _, c := range choices {
		if c.QuotaKey == "" {
			if err := r.upsertProviderLevelChoice(ctx, ownerUserID, c, now); err != nil {
				return err
			}
		}
	}
	for _, key := range resetKeys {
		if key.QuotaKey != "" {
			c := domain.LevelModelChoice{Tool: key.Tool, Provider: key.Provider, QuotaKey: key.QuotaKey, LevelRank: key.Rank}
			if err := r.upsertQuotaLevelChoice(ctx, ownerUserID, c, nil, now); err != nil {
				return err
			}
		}
	}
	for _, c := range choices {
		if c.QuotaKey != "" {
			modelID := strings.TrimSpace(c.ModelID)
			if err := r.upsertQuotaLevelChoice(ctx, ownerUserID, c, &modelID, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *OrchestrationRepo) resetProviderLevelChoice(ctx context.Context, ownerUserID int64, key orchestrationports.LevelChoiceKey) error {
	provider := strings.ToLower(strings.TrimSpace(key.Provider))
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM user_level_model_choices
		WHERE owner_user_id = $1 AND tool = $2 AND provider = $3 AND level_rank = $4
	`, ownerUserID, key.Tool, provider, key.Rank); err != nil {
		return fmt.Errorf("delete user level model choice (%s, %s, %d): %w", key.Tool, key.Provider, key.Rank, err)
	}
	return r.deleteQuotaLevelChoices(ctx, ownerUserID, key.Tool, provider, key.Rank)
}

func (r *OrchestrationRepo) upsertProviderLevelChoice(ctx context.Context, ownerUserID int64, c domain.LevelModelChoice, now time.Time) error {
	provider := strings.ToLower(strings.TrimSpace(c.Provider))
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (owner_user_id, tool, provider, level_rank) DO UPDATE
		SET model_id = EXCLUDED.model_id,
		    updated_at = EXCLUDED.updated_at
	`, ownerUserID, c.Tool, provider, c.LevelRank, strings.TrimSpace(c.ModelID), now.UTC()); err != nil {
		return fmt.Errorf("upsert user level model choice (%s, %s, %d, %q): %w", c.Tool, c.Provider, c.LevelRank, c.ModelID, err)
	}
	return r.deleteQuotaLevelChoices(ctx, ownerUserID, c.Tool, provider, c.LevelRank)
}

func (r *OrchestrationRepo) deleteQuotaLevelChoices(ctx context.Context, ownerUserID int64, tool, provider string, rank int) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM user_quota_level_model_choices
		WHERE owner_user_id = $1 AND tool = $2 AND ($3 = '' OR provider = $3) AND level_rank = $4
	`, ownerUserID, tool, provider, rank); err != nil {
		return fmt.Errorf("delete per-quota level model choices (%s, %s, %d): %w", tool, provider, rank, err)
	}
	return nil
}

func (r *OrchestrationRepo) upsertQuotaLevelChoice(ctx context.Context, ownerUserID int64, c domain.LevelModelChoice, modelID *string, now time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO user_quota_level_model_choices (owner_user_id, tool, provider, quota_key, level_rank, model_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (owner_user_id, tool, provider, quota_key, level_rank) DO UPDATE
		SET model_id = EXCLUDED.model_id,
		    updated_at = EXCLUDED.updated_at
	`, ownerUserID, c.Tool, strings.ToLower(strings.TrimSpace(c.Provider)), c.QuotaKey, c.LevelRank, modelID, now.UTC()); err != nil {
		return fmt.Errorf("upsert per-quota level model choice (%s, %s, %s, %d): %w", c.Tool, c.Provider, c.QuotaKey, c.LevelRank, err)
	}
	return nil
}

// ListUserLevelModelChoicesByOwners returns per-level model choices per owner in
// one batch query (#838).
func (r *OrchestrationRepo) ListUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error) {
	out := make(map[int64][]domain.LevelModelChoice)
	if len(ownerUserIDs) == 0 {
		return out, nil
	}
	seen := make(map[int64]struct{}, len(ownerUserIDs))
	uniq := make([]int64, 0, len(ownerUserIDs))
	for _, id := range ownerUserIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT owner_user_id, tool, provider, quota_key, level_rank, model_id, updated_at
		FROM `+levelChoiceRowsSQL+` c
		WHERE owner_user_id = ANY($1::bigint[])
		ORDER BY owner_user_id ASC, tool ASC, provider ASC, quota_key ASC, level_rank ASC
	`, uniq)
	if err != nil {
		return nil, fmt.Errorf("list user level model choices by owners: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var ownerID int64
		var c domain.LevelModelChoice
		var modelID *string
		var updatedAt time.Time
		if err := rows.Scan(&ownerID, &c.Tool, &c.Provider, &c.QuotaKey, &c.LevelRank, &modelID, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan user level model choice: %w", err)
		}
		c.SetStoredModel(modelID)
		out[ownerID] = append(out[ownerID], c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user level model choices by owners: %w", err)
	}
	return out, nil
}
