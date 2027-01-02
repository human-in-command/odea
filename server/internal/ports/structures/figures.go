package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type FigureRepository interface {
	ListFigureEvents(ctx context.Context, ownerUserID, structureID int64, since, now time.Time) ([]domain.FigureEvent, error)
}
