package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// ListBlockVersionSnapshots returns historical version snapshots grouped by
// block ID for deriving superseded verdicts and previous content.
func (s *Service) ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) (map[int64][]contentports.BlockVersionSnapshot, error) {
	if len(blockIDs) == 0 {
		return nil, nil
	}
	rows, err := s.stores.BlockReads.ListBlockVersionSnapshots(ctx, blockIDs)
	if err != nil {
		return nil, err
	}
	byBlock := make(map[int64][]contentports.BlockVersionSnapshot, len(blockIDs))
	for _, sn := range rows {
		byBlock[sn.BlockID] = append(byBlock[sn.BlockID], sn)
	}
	return byBlock, nil
}

func (s *Service) ListBlockVersions(ctx context.Context, blockID int64) ([]domain.BlockVersion, error) {
	return s.stores.BlockReads.ListBlockVersions(ctx, blockID)
}

// GetBlockView loads a block summary together with its author, panel, section,
// remarks, and open proposals in threadID.
func (s *Service) GetBlockView(ctx context.Context, actor domain.Actor, threadID, blockID int64) (domain.Block, error) {
	b, err := s.stores.BlockReads.GetBlockView(ctx, threadID, blockID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Block{}, domain.NotFound(apiv3.CodeNotFound, "Block not found.", "Verify the block ID.")
		}
		return domain.Block{}, err
	}
	detail, err := s.GetBlockDetail(ctx, actor, threadID, blockID)
	if err != nil {
		return domain.Block{}, err
	}
	b.Author = detail.Author
	b.Choices = detail.Choices
	b.Beside = detail.Beside
	b.PanelID = detail.PanelID
	b.HasContents = detail.HasContents
	b.SectionID = detail.SectionID
	b.Remarks = detail.Remarks
	b.OpenProposals = detail.OpenProposals
	b.Attachment = detail.Attachment
	b.Claim = detail.Claim
	b.Progress = detail.Progress
	return b, nil
}
