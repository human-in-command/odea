package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForgeAliasesRepository = (*UIRepo)(nil)

// ListUIForgeAliases returns forge host aliases owned by ownerUserID ordered by alias host.
func (r *UIRepo) ListUIForgeAliases(ctx context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error) {
	items := make([]domain.ForgeAliasRow, 0)
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, alias_host, canonical_host, created_at, created_by
		FROM forge_aliases
		WHERE owner_user_id = $1
		ORDER BY alias_host ASC, id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list forge aliases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row domain.ForgeAliasRow
		if err := rows.Scan(&row.ID, &row.AliasHost, &row.CanonicalHost, &row.CreatedAt, &row.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan forge alias: %w", err)
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate forge aliases: %w", err)
	}
	return items, nil
}

// UpsertUIForgeAlias creates or updates a forge host alias owned by ownerUserID.
func (r *UIRepo) UpsertUIForgeAlias(ctx context.Context, ownerUserID int64, aliasHost, canonicalHost, createdBy string) (int64, time.Time, error) {
	var (
		id        int64
		createdAt time.Time
	)
	err := r.q(ctx).QueryRow(ctx, `
		INSERT INTO forge_aliases (owner_user_id, alias_host, canonical_host, created_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (owner_user_id, alias_host)
		DO UPDATE SET canonical_host = EXCLUDED.canonical_host
		RETURNING id, created_at
	`, ownerUserID, aliasHost, canonicalHost, createdBy).Scan(&id, &createdAt)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("upsert forge alias: %w", err)
	}
	return id, createdAt, nil
}

// DeleteUIForgeAlias removes a forge host alias owned by ownerUserID and reports whether a row was deleted.
func (r *UIRepo) DeleteUIForgeAlias(ctx context.Context, aliasID, ownerUserID int64) (bool, error) {
	tag, err := r.q(ctx).Exec(ctx, `DELETE FROM forge_aliases WHERE id = $1 AND owner_user_id = $2`, aliasID, ownerUserID)
	if err != nil {
		return false, fmt.Errorf("delete forge alias %d: %w", aliasID, err)
	}
	return tag.RowsAffected() > 0, nil
}
