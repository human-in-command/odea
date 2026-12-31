package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIForgeAliasesRepository interface {
	ListUIForgeAliases(ctx context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error)
	UpsertUIForgeAlias(ctx context.Context, ownerUserID int64, aliasHost, canonicalHost, createdBy string) (int64, time.Time, error)
	DeleteUIForgeAlias(ctx context.Context, aliasID, ownerUserID int64) (bool, error)
}
