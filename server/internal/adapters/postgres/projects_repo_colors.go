package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

func (r *ProjectsRepo) ListProjectColors(ctx context.Context, ownerUserID int64) ([]domain.RegisteredProjectColor, error) {
	rows, err := r.q(ctx).Query(ctx, `SELECT repo, slot, COALESCE(color, '') FROM repo_colors WHERE owner_user_id = $1`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list project colors of owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()
	var out []domain.RegisteredProjectColor
	for rows.Next() {
		var c domain.RegisteredProjectColor
		if err := rows.Scan(&c.Key, &c.Slot, &c.Hex); err != nil {
			return nil, fmt.Errorf("scan project color: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (r *ProjectsRepo) SetRepoColorSlot(ctx context.Context, ownerUserID int64, repo string, slot int, setBy string, now time.Time) error {
	return upsertRepoColorSlot(ctx, r.q(ctx), ownerUserID, repo, slot, setBy, now)
}
