package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// loadOwnerModelSelectionDataSQL extends loadOwnerToolAccountDataSQL with the
// other owner reads of GET /api/v3/ui/model-selection (#1435):
//   - users.auto_switch_on_unavailable (GetUserAutoSwitchOnUnavailable)
//   - user_level_overrides (ListUserLevelOverrides)
//   - the level model choices, both tables (ListUserLevelModelChoices)
//   - ListProviderLastLaunches (providerLastLaunchesSQL)
//
// Any change to filters, ordering or scanned columns in those functions must be
// applied here in lockstep (and vice versa). $1 is the owner, $2 the spawn
// action type.
const loadOwnerModelSelectionDataSQL = `
SELECT` + ownerToolAccountColumnsSQL + `,
	(SELECT u.auto_switch_on_unavailable FROM users u WHERE u.id = $1),
	COALESCE((
		SELECT json_agg(json_build_object(
			'owner_user_id', o.owner_user_id,
			'tool', o.tool,
			'provider', o.provider,
			'model_id', o.model_id,
			'rank', o.rank,
			'updated_at', o.updated_at
		) ORDER BY o.tool ASC, o.provider ASC, o.model_id ASC)
		FROM user_level_overrides o
		WHERE o.owner_user_id = $1 AND o.rank = 0
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'tool', c.tool,
			'provider', c.provider,
			'quota_key', c.quota_key,
			'level_rank', c.level_rank,
			'model_id', c.model_id
		) ORDER BY c.tool ASC, c.provider ASC, c.quota_key ASC, c.level_rank ASC)
		FROM ` + levelChoiceRowsSQL + ` c
		WHERE c.owner_user_id = $1
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object('provider', ll.provider, 'account_id', ll.account_id, 'model', ll.model, 'at', ll.at))
		FROM (` + providerLastLaunchesSQL + `) ll(provider, account_id, model, at)
	), '[]'::json)
`

type ownerLevelOverrideRow struct {
	OwnerUserID int64     `json:"owner_user_id"`
	Tool        string    `json:"tool"`
	Provider    string    `json:"provider"`
	ModelID     string    `json:"model_id"`
	Rank        int       `json:"rank"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ownerLevelChoiceRow struct {
	Tool      string  `json:"tool"`
	Provider  string  `json:"provider"`
	QuotaKey  string  `json:"quota_key"`
	LevelRank int     `json:"level_rank"`
	ModelID   *string `json:"model_id"`
}

type ownerLastLaunchRow struct {
	Provider  string    `json:"provider"`
	AccountID int64     `json:"account_id"`
	Model     string    `json:"model"`
	At        time.Time `json:"at"`
}

// LoadOwnerModelSelectionData loads everything GET /api/v3/ui/model-selection
// reads for an owner (tool accounts, quotas, installations, auto-switch flag,
// level overrides and choices, last launch per provider) in one PostgreSQL
// round-trip.
func (r *OrchestrationRepo) LoadOwnerModelSelectionData(ctx context.Context, ownerUserID int64) (orchestrationports.OwnerModelSelectionData, error) {
	q := QuerierFromContext(ctx, r.pool)
	var accountsJSON, quotasJSON, installationsJSON, overridesJSON, choicesJSON, launchesJSON []byte
	var autoSwitch *bool
	if err := q.QueryRow(ctx, loadOwnerModelSelectionDataSQL, ownerUserID, domain.ActionTypeSessionSpawn).Scan(
		&accountsJSON, &quotasJSON, &installationsJSON, &autoSwitch, &overridesJSON, &choicesJSON, &launchesJSON,
	); err != nil {
		return orchestrationports.OwnerModelSelectionData{}, fmt.Errorf("load model selection data for owner %d: %w", ownerUserID, err)
	}
	var out orchestrationports.OwnerModelSelectionData
	var err error
	if out.Accounts, err = decodeOwnerToolAccounts(accountsJSON); err != nil {
		return out, fmt.Errorf("decode tool accounts for owner %d: %w", ownerUserID, err)
	}
	if out.Quotas, err = decodeOwnerQuotas(quotasJSON); err != nil {
		return out, fmt.Errorf("decode quotas for owner %d: %w", ownerUserID, err)
	}
	if out.Installations, err = decodeOwnerInstallations(installationsJSON); err != nil {
		return out, fmt.Errorf("decode installations for owner %d: %w", ownerUserID, err)
	}
	out.AutoSwitchOnUnavailable = domain.DefaultAutoSwitchOnUnavailable
	if autoSwitch != nil {
		out.AutoSwitchOnUnavailable = *autoSwitch
	}
	if out.LevelOverrides, out.LevelChoices, out.LastLaunches, err = decodeOwnerLevelData(overridesJSON, choicesJSON, launchesJSON); err != nil {
		return out, fmt.Errorf("decode level data for owner %d: %w", ownerUserID, err)
	}
	return out, nil
}

func decodeOwnerLevelData(overridesJSON, choicesJSON, launchesJSON []byte) ([]domain.UserLevelOverride, []domain.LevelModelChoice, []domain.ProviderLastLaunch, error) {
	var ovRows []ownerLevelOverrideRow
	if err := json.Unmarshal(overridesJSON, &ovRows); err != nil {
		return nil, nil, nil, err
	}
	var chRows []ownerLevelChoiceRow
	if err := json.Unmarshal(choicesJSON, &chRows); err != nil {
		return nil, nil, nil, err
	}
	var llRows []ownerLastLaunchRow
	if err := json.Unmarshal(launchesJSON, &llRows); err != nil {
		return nil, nil, nil, err
	}
	overrides := make([]domain.UserLevelOverride, 0, len(ovRows))
	for _, row := range ovRows {
		overrides = append(overrides, domain.UserLevelOverride{
			OwnerUserID: row.OwnerUserID, Tool: row.Tool, Provider: row.Provider,
			ModelID: row.ModelID, Rank: row.Rank, UpdatedAt: row.UpdatedAt,
		})
	}
	choices := make([]domain.LevelModelChoice, 0, len(chRows))
	for _, row := range chRows {
		choice := domain.LevelModelChoice{Tool: row.Tool, Provider: row.Provider, QuotaKey: row.QuotaKey, LevelRank: row.LevelRank}
		choice.SetStoredModel(row.ModelID)
		choices = append(choices, choice)
	}
	launches := make([]domain.ProviderLastLaunch, 0, len(llRows))
	for _, row := range llRows {
		launches = append(launches, domain.ProviderLastLaunch{Provider: row.Provider, AccountID: row.AccountID, Model: row.Model, At: row.At})
	}
	return overrides, choices, launches, nil
}
