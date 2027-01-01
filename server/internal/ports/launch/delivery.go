package launch

import (
	"context"
	"time"
)

type DeliveryStateRepository interface {
	// Only a turn that really succeeds lifts a turn failure: ClearTurnBlockage clears only a 'turn' state.
	SetTurnFailureBlockage(ctx context.Context, sessionID int64, cause, kind string, now time.Time) error
	ClearTurnBlockage(ctx context.Context, sessionID int64) error
}
