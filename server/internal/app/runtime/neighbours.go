package runtime

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type handoffSide interface {
	AutoSuccessorConfig(ctx context.Context, userID int64) domain.UserAutoSuccessorConfig
	MaybeTriggerAutoHandoffs(ctx context.Context, actor domain.Actor, items []AutoHandoffMetricItem, autoCfg domain.UserAutoSuccessorConfig, now time.Time) []bool
}

type launchSide interface {
	WaitConnectorEvents(ctx context.Context, actor domain.Actor, wait time.Duration) (ConnectorWaitResult, error)
	MaybeRecordLaunchConfigDrift(ctx context.Context, actor domain.Actor, it ConnectorSessionMetricInput, prevModel, prevReasoning string, now time.Time)
	TerminateSession(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.Action, error)
}

type ConnectorWaitResult struct {
	Actions    []domain.Action
	Woken      bool
	ServerTime time.Time
}
