package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ReliefRepository interface {
	FindReliefSuccessorByKey(ctx context.Context, machineID int64, sessionKey string) (int64, error)
	CreateHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error)
	GetHandoffByActionID(ctx context.Context, actionID int64) (domain.Handoff, error)
	RepointHandoffLaunch(ctx context.Context, handoffID, actionID int64, now time.Time) error
	UpdateHandoffNoteAndLaunch(ctx context.Context, handoffID int64, note string, actionID int64, depositedAt time.Time) (domain.Handoff, error)
}
