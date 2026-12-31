package launch

import (
	"context"
	"time"
)

// DeliveryStateRepository reads batch session/credit states and updates
// turn-failure blockage state.
type DeliveryStateRepository interface {
	// SetTurnFailureBlockage records a failed turn on the session: author
	// 'turn'. ClearTurnBlockage clears only a 'turn' state (no-op otherwise):
	// only a turn that really succeeds lifts a turn failure.
	SetTurnFailureBlockage(ctx context.Context, sessionID int64, cause, kind string, now time.Time) error
	ClearTurnBlockage(ctx context.Context, sessionID int64) error
}
