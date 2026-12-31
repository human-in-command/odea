package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type ToolAccountRepository interface {
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
}
