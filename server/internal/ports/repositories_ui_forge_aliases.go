package ports

import (
	"context"
	"time"
)

// ForgeAliasRow holds a forge host alias owned by a user.
type ForgeAliasRow struct {
	ID            int64
	AliasHost     string
	CanonicalHost string
	CreatedAt     time.Time
	CreatedBy     string
}

// UIForgeAliasesRepository persists operator-owned forge host aliases for /api/v3/ui/forge-aliases.
type UIForgeAliasesRepository interface {
	ListUIForgeAliases(ctx context.Context, ownerUserID int64) ([]ForgeAliasRow, error)
	UpsertUIForgeAlias(ctx context.Context, ownerUserID int64, aliasHost, canonicalHost, createdBy string) (int64, time.Time, error)
	DeleteUIForgeAlias(ctx context.Context, aliasID, ownerUserID int64) (bool, error)
}
