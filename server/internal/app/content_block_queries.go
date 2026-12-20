package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListBlockVersionSnapshots returns historical version snapshots grouped by
// block ID for deriving superseded verdicts and previous content.
func (s *ContentService) ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) (map[int64][]ports.BlockVersionSnapshot, error) {
	if len(blockIDs) == 0 {
		return nil, nil
	}
	rows, err := s.repo.ListBlockVersionSnapshots(ctx, blockIDs)
	if err != nil {
		return nil, err
	}
	byBlock := make(map[int64][]ports.BlockVersionSnapshot, len(blockIDs))
	for _, sn := range rows {
		byBlock[sn.BlockID] = append(byBlock[sn.BlockID], sn)
	}
	return byBlock, nil
}
