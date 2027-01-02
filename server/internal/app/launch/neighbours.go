package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type handoffSide interface {
	CompleteHandoffInAttachTx(txCtx context.Context, act domain.Action, sess domain.SessionDetail, paramHandoffID int64, now time.Time) (bool, int64, []domain.HandoffTransferredThread, error)
	AfterHandoffAttached(ctx context.Context, handoffID int64, successor domain.SessionDetail, now time.Time)
	RetryWake(ctx context.Context, req WakeRequest, failedAt time.Time) error
	CurrentSetup(ctx context.Context, sess domain.SessionDetail) (model, effort string, err error)
	RetryRejectedHandoffLaunch(ctx context.Context, handoffID, rejectedActionID int64, reasonCode, reason string) (bool, error)
}
