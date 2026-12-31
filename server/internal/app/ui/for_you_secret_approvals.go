package ui

import (
	"context"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

type ForYouSecretApproval struct {
	Row           uiports.UIForYouSecretApprovalRow
	RecipientTool string
}

func (s *Service) ListForYouSecretApprovals(ctx context.Context, userID int64) ([]ForYouSecretApproval, error) {
	if s.stores.ForYouOwnerCards == nil {
		return []ForYouSecretApproval{}, nil
	}
	rows, err := s.stores.ForYouOwnerCards.ListForYouSecretApprovals(ctx, userID, s.clock.Now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]ForYouSecretApproval, 0, len(rows))
	for _, row := range rows {
		if row.RecipientOwnerID != userID {
			row.RecipientHandle = ""
		}
		out = append(out, ForYouSecretApproval{
			Row:           row,
			RecipientTool: domain.InferSessionTool(row.RecipientAdapter, row.RecipientAgentType),
		})
	}
	return out, nil
}
