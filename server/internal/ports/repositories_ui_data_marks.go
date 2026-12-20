package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// AccountMarks is what the owner says of one of their subscriptions.
type AccountMarks struct {
	ZDR        domain.ZDRMark
	Supervised bool
}

// UIDataMarksRepository reads and updates owner data marks on tool accounts.
type UIDataMarksRepository interface {
	LoadAccountMarks(ctx context.Context, ownerUserID int64, all bool) (map[int64]AccountMarks, error)
	ToolAccountOwnedExists(ctx context.Context, accountID, ownerUserID int64) (bool, error)
	ApplyToolAccountMarks(ctx context.Context, accountID int64, states map[string]string, now time.Time, decidedBy string) error
}
