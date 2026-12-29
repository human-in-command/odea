package content

import (
	"context"
	"time"
)

type PanelClaimRepository interface {
	LockPanelClaim(ctx context.Context, blockID int64) (PanelState, error)
	SetPanelWriter(ctx context.Context, panelID int64, sessionID *int64, since *time.Time) error
	MarkPanelWritten(ctx context.Context, panelID int64) error
}
