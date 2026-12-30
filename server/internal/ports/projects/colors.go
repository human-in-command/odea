package projects

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ProjectColors interface {
	ListProjectColors(ctx context.Context, ownerUserID int64) ([]domain.RegisteredProjectColor, error)
	SetRepoColorSlot(ctx context.Context, ownerUserID int64, repo string, slot int, setBy string, now time.Time) error
}
