package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIForgeAliasesRepository persists operator-owned forge host aliases for /api/v3/ui/forge-aliases.
type UIForgeAliasesRepository interface {
	ListUIForgeAliases(ctx context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error)
	UpsertUIForgeAlias(ctx context.Context, ownerUserID int64, aliasHost, canonicalHost, createdBy string) (int64, time.Time, error)
	DeleteUIForgeAlias(ctx context.Context, aliasID, ownerUserID int64) (bool, error)
}
