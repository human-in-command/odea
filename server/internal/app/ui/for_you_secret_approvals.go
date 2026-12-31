package ui

import (
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

type ForYouSecretApproval struct {
	Row           uiports.UIForYouSecretApprovalRow
	RecipientTool string
}

func forYouSecretApprovalCards(userID int64, rows []uiports.UIForYouSecretApprovalRow) []ForYouSecretApproval {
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
	return out
}
