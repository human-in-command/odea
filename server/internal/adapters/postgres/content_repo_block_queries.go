package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/ports"
)

func (r *ContentRepo) ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) ([]ports.BlockVersionSnapshot, error) {
	if len(blockIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT block_id, version, status, content
		FROM block_versions
		WHERE block_id = ANY($1)
		ORDER BY block_id, version DESC
	`, blockIDs)
	if err != nil {
		return nil, fmt.Errorf("list block version snapshots: %w", err)
	}
	defer rows.Close()

	var out []ports.BlockVersionSnapshot
	for rows.Next() {
		var sn ports.BlockVersionSnapshot
		if rows.Scan(&sn.BlockID, &sn.Version, &sn.Status, &sn.Content) == nil {
			out = append(out, sn)
		}
	}
	return out, nil
}
