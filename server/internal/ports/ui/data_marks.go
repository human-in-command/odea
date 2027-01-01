package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AccountMarks struct {
	ZDR        domain.ZDRMark
	Supervised bool
}

type UIDataMarksRepository interface {
	LoadAccountMarks(ctx context.Context, ownerUserID int64) (map[int64]AccountMarks, error)
	ToolAccountOwnedExists(ctx context.Context, accountID, ownerUserID int64) (bool, error)
	ApplyToolAccountMarks(ctx context.Context, accountID int64, states map[string]string, now time.Time, decidedBy string) error
}
