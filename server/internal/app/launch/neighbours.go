package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type handoffSide interface {
	CompleteHandoffInAttachTx(txCtx context.Context, act domain.Action, sess domain.SessionDetail, paramHandoffID int64, now time.Time) (bool, int64, []domain.HandoffTransferredThread, error)
	SignalReplacedSessionInTx(txCtx context.Context, old domain.SessionDetail, line string, now time.Time) error
	AfterHandoffAttached(ctx context.Context, handoffID int64, successor domain.SessionDetail, now time.Time)
	RetryWake(ctx context.Context, req WakeRequest, failedAt time.Time) error
}
